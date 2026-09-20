package main

import (
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// distHeadersName is the filename Cloudflare Pages and Netlify read
// response-header rules from. It is not an asset: the host consumes it at
// deploy time and never serves it.
const distHeadersName = "_headers"

// distNotFoundName is the page a static host serves for a path that matches no
// file. Without it Cloudflare Pages treats the site as a single-page app and
// answers *every* unmatched path with index.html and a 200 — so /README.md,
// /_headers and a typo all return the app, and nothing 404s. The server has no
// equivalent because http.NotFound is already the default there.
//
// It is not in assetNames: the server never serves it, and requiring it in
// web/ would add a third file there that is not an asset.
const distNotFoundName = "404.html"

// notFoundPage is the body of that page.
//
// No inline <style> or <script>: the Content-Security-Policy above allows
// neither, and a 404 page that the policy blocks is a worse failure than the
// one it replaces. It links the real stylesheet, so it inherits the site's
// colours and dark mode for free.
//
// English only. The app is localised through i18n.js, which app.js wires up —
// machinery worth more than a page whose whole job is to say "not here".
const notFoundPage = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <meta name="referrer" content="no-referrer" />
    <title>hidden — not found</title>
    <link rel="stylesheet" href="/styles.css" />
  </head>
  <body>
    <header class="site-header">
      <h1>hidden</h1>
      <p class="tagline">There is nothing at this address.</p>
    </header>
    <main>
      <p><a href="/">Go to the app</a></p>
    </main>
  </body>
</html>
`

// distFileMode is world-readable on purpose. Everything -dist writes is about
// to be published; the assets are the same bytes any visitor can fetch.
const (
	distFileMode = 0o644
	distDirMode  = 0o755
)

// runDist assembles the deployable static site in outDir and returns a process
// exit code.
//
// HSTS is unconditional here, unlike the -hsts flag that guards it when
// serving: the reason to keep it off is a developer's browser being pinned to
// HTTPS for localhost, and a static host is reachable over TLS and nothing
// else.
func runDist(srcDir, outDir string, logger *slog.Logger) int {
	s, err := newSite(srcDir, true)
	if err != nil {
		logger.Error("load assets", "error", err, "dir", srcDir)
		return 1
	}

	if err := writeDist(s, outDir); err != nil {
		logger.Error("write static site", "error", err, "dist", outDir)
		return 1
	}

	logger.Info("wrote static site",
		"dist", outDir,
		"assets", len(s.assets),
		"headers", distHeadersName,
		"not_found", distNotFoundName,
	)
	return 0
}

// writeDist writes the allowlisted assets and the _headers file into outDir.
//
// The bytes come from an already-loaded site rather than from a second pass
// over the source directory, so a static deploy inherits the guarantees the
// server already enforces: the same allowlist, the same loud failure on a
// missing build output, and the same content-type validation.
//
// Nothing is precompressed. The server picks a .br or .gz sibling itself, but
// a static host compresses on the fly and never looks for those files, so
// shipping them would publish bytes nobody requests.
func writeDist(s *site, outDir string) error {
	if err := os.MkdirAll(outDir, distDirMode); err != nil {
		return fmt.Errorf("create %s: %w", outDir, err)
	}

	for _, name := range assetNames {
		a, ok := s.assets[name]
		if !ok {
			return fmt.Errorf("asset %s was not loaded", name)
		}

		path := filepath.Join(outDir, name)
		if err := os.WriteFile(path, a.identity.body, distFileMode); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
	}

	// Both of these are host-contract files rather than assets: the host reads
	// _headers and never serves it, and serves 404.html only for a path that
	// matches nothing.
	for name, body := range map[string]string{
		distHeadersName:  s.headersFile(),
		distNotFoundName: notFoundPage,
	} {
		path := filepath.Join(outDir, name)
		if err := os.WriteFile(path, []byte(body), distFileMode); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
	}

	return nil
}

// headersFile renders the _headers rule that reproduces the server's response
// headers on a host that runs no code of ours.
//
// It calls setSecurityHeaders rather than restating the header set, which is
// what keeps the two deployment paths honest: a header added to the server
// appears in the next build's _headers without anyone remembering to copy it.
func (s *site) headersFile() string {
	h := make(http.Header)
	s.setSecurityHeaders(h)

	// serveAsset sets this per response, so it is not part of the security
	// header set — but it has to reach a static host all the same, or repeat
	// visitors re-download the 4 MB module instead of revalidating it.
	h.Set("Cache-Control", "no-cache")

	var b strings.Builder
	b.WriteString("# Generated by `make dist` from cmd/hidden-web. Do not edit.\n")
	b.WriteString("#\n")
	b.WriteString("# The source of truth is setSecurityHeaders in cmd/hidden-web/site.go,\n")
	b.WriteString("# which is what the container sends for the same site.\n")
	b.WriteString("/*\n")
	for _, name := range slices.Sorted(maps.Keys(h)) {
		fmt.Fprintf(&b, "  %s: %s\n", name, h.Get(name))
	}

	return b.String()
}
