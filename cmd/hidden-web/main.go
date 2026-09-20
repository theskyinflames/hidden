// Command hidden-web serves the browser app — the static assets in web/ and
// the WebAssembly module built from cmd/hidden-wasm.
//
// It deliberately imports neither internal/lib nor internal/app. All of the
// cryptography runs in the visitor's browser, so this program never sees a
// passphrase, a secret or a key, and compromising it cannot weaken the
// cryptography. It exists to control response headers — a <meta> Content
// Security Policy cannot deliver frame-ancestors — and to serve brotli-11
// precompressed bytes, which no free static host will.
//
// With -dist it does not serve at all: it writes the published assets and a
// _headers file for a static host to deploy. That path gives up precompression
// and keeps the header policy, and it is what makes the same header set
// deployable either way.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// defaultPort sits above 1024 so the container never needs
	// CAP_NET_BIND_SERVICE and can run as an unprivileged user.
	defaultPort = 8080

	// shutdownGrace bounds how long in-flight responses have to finish after
	// SIGTERM. Cloud Run and friends send it before killing the instance.
	shutdownGrace = 10 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("hidden-web", flag.ContinueOnError)
	var (
		port = fs.Int("port", 0, "TCP port to listen on; overrides $PORT (default 8080)")
		dir  = fs.String("dir", "web", "directory holding the published assets")
		hsts = fs.Bool("hsts", false, "send Strict-Transport-Security; only set this when served over TLS")
		dist = fs.String("dist", "", "assemble the deployable static site in this directory and exit, instead of serving")
	)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(fs.Output(), `hidden-web serves the browser app as static files.

Usage:
  hidden-web [-port N] [-dir path] [-hsts]
  hidden-web [-dir path] -dist path

The port is taken from -port, then $PORT, then 8080. Do not set -hsts when
serving plain HTTP: a browser that receives the header will refuse to talk
HTTP to that host afterwards.

With -dist the program serves nothing: it writes the published assets and a
_headers file to that directory for a static host to deploy, then exits. HSTS
is always on in that output, and -port is ignored.`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// The static-host path. It shares the allowlist, the asset loader and the
	// header policy with the server below, and diverges only in writing them
	// to disk rather than to a response.
	if *dist != "" {
		return runDist(*dir, *dist, logger)
	}

	listenPort, source, err := resolvePort(*port, os.Getenv("PORT"))
	if err != nil {
		logger.Error("resolve port", "error", err)
		return 2
	}

	site, err := newSite(*dir, *hsts)
	if err != nil {
		logger.Error("load assets", "error", err, "dir", *dir)
		return 1
	}

	srv := &http.Server{
		Addr:    net.JoinHostPort("0.0.0.0", strconv.Itoa(listenPort)),
		Handler: site,
		// Go's zero-value Server has no timeouts at all, which leaves an
		// exposed listener open to slowloris. WriteTimeout is generous because
		// the WASM module is 4 MB uncompressed and a phone on a slow link is a
		// legitimate client, not an attack.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	logger.Info("listening",
		"addr", srv.Addr,
		"port_source", source,
		"dir", *dir,
		"assets", len(site.assets),
		"hsts", *hsts,
	)

	return serve(srv, logger)
}

// serve runs the server until it fails or the process is asked to stop, then
// drains in-flight requests.
func serve(srv *http.Server, logger *slog.Logger) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listenErr := make(chan error, 1)
	go func() { listenErr <- srv.ListenAndServe() }()

	select {
	case err := <-listenErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("listen", "error", err)
			return 1
		}
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown", "error", err)
			return 1
		}
	}
	return 0
}

// resolvePort resolves the listening port from, in order of precedence, the
// -port flag, the PORT environment variable, and the default. It returns the
// port alongside the name of the source it came from, so a misconfigured
// deployment is one log line to diagnose.
//
// A flag value of zero means "not set": binding an ephemeral port would leave
// the container reachable on an address nobody can predict.
func resolvePort(flagPort int, env string) (int, string, error) {
	switch {
	case flagPort != 0:
		if err := validatePort(flagPort); err != nil {
			return 0, "", fmt.Errorf("-port flag: %w", err)
		}
		return flagPort, "-port flag", nil

	case strings.TrimSpace(env) != "":
		port, err := strconv.Atoi(strings.TrimSpace(env))
		if err != nil {
			return 0, "", errors.New("PORT environment variable: not a number")
		}
		if err := validatePort(port); err != nil {
			return 0, "", fmt.Errorf("PORT environment variable: %w", err)
		}
		return port, "PORT environment variable", nil

	default:
		return defaultPort, "default", nil
	}
}

func validatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("port %d out of range 1-65535", port)
	}
	return nil
}
