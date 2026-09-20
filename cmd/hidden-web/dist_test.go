package main

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// newTestDist assembles a static site from a temp source directory and returns
// the output directory.
func newTestDist(t *testing.T, extra map[string]string) (*site, string) {
	t.Helper()

	s := newTestSite(t, true, extra)
	out := filepath.Join(t.TempDir(), "dist")
	require.NoError(t, writeDist(s, out))
	return s, out
}

// parseHeadersFile reads the rules under the single "/*" section of a _headers
// file, ignoring comments.
func parseHeadersFile(t *testing.T, body string) http.Header {
	t.Helper()

	h := make(http.Header)
	section := false
	for line := range strings.SplitSeq(body, "\n") {
		switch {
		case strings.TrimSpace(line) == "", strings.HasPrefix(line, "#"):
			continue
		case !strings.HasPrefix(line, " "):
			require.Equal(t, "/*", strings.TrimSpace(line), "unexpected path section")
			section = true
		default:
			require.True(t, section, "header rule before any path section")
			name, value, found := strings.Cut(line, ":")
			require.True(t, found, "malformed rule %q", line)
			h.Set(strings.TrimSpace(name), strings.TrimSpace(value))
		}
	}
	return h
}

func TestWriteDistShipsTheAllowlistAndNothingElse(t *testing.T) {
	t.Parallel()

	// README.md and smoke.html live next to the real assets in web/. The whole
	// point of an allowlist is that they cannot reach a host that would happily
	// serve them, which is the failure the server avoids by never looking at
	// the filesystem for a request-supplied path.
	_, out := newTestDist(t, map[string]string{
		"README.md":  "not an asset",
		"smoke.html": "not an asset",
	})

	entries, err := os.ReadDir(out)
	require.NoError(t, err)

	got := make([]string, 0, len(entries))
	for _, e := range entries {
		got = append(got, e.Name())
	}

	want := append(slices.Clone(assetNames), distHeadersName, distNotFoundName)
	require.ElementsMatch(t, want, got)
}

func TestWriteDistShipsANotFoundPage(t *testing.T) {
	t.Parallel()

	// Without this file Cloudflare Pages falls back to single-page-app
	// behaviour and answers every unmatched path with index.html and a 200 —
	// so /README.md, /_headers and any typo return the app and nothing 404s.
	// The server 404s natively, so this divergence exists only on the static
	// path and only a deployed site reveals it.
	_, out := newTestDist(t, nil)

	body, err := os.ReadFile(filepath.Join(out, distNotFoundName))
	require.NoError(t, err)
	require.Equal(t, notFoundPage, string(body))
}

func TestNotFoundPageSurvivesTheContentSecurityPolicy(t *testing.T) {
	t.Parallel()

	// style-src 'self' blocks an inline <style> and script-src blocks an inline
	// <script>, so a 404 page written with either renders unstyled or not at
	// all — a worse failure than the one it was added to fix, and invisible
	// until someone hits a missing path on the deployed site.
	require.NotContains(t, notFoundPage, "<style")
	require.NotContains(t, notFoundPage, "<script")
	require.NotContains(t, notFoundPage, "style=")

	// Whatever it does reference has to be a real asset, or the page 404s from
	// inside the 404.
	require.Contains(t, assetNames, "styles.css")
	require.Contains(t, notFoundPage, `href="/styles.css"`)
}

func TestNotFoundPageIsNotAnAsset(t *testing.T) {
	t.Parallel()

	// The server answers with http.NotFound, so requiring 404.html in web/
	// would add a third file there that is not an asset — the hazard the
	// allowlist exists to contain.
	require.NotContains(t, assetNames, distNotFoundName)

	rec := get(t, newTestSite(t, false, nil), "/"+distNotFoundName, nil)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestWriteDistOmitsPrecompressedSiblings(t *testing.T) {
	t.Parallel()

	// The server picks these itself; a static host compresses on the fly and
	// never asks for them, so publishing them would upload dead bytes.
	s, out := newTestDist(t, map[string]string{
		"index.html.br": "brotli",
		"index.html.gz": "gzip",
	})

	// The source directory really did have them — otherwise this asserts
	// nothing about writeDist.
	require.NotEmpty(t, s.assets["index.html"].encoded)

	for _, name := range []string{"index.html.br", "index.html.gz"} {
		_, err := os.Stat(filepath.Join(out, name))
		require.ErrorIs(t, err, os.ErrNotExist, name)
	}
}

func TestWriteDistWritesIdentityBodies(t *testing.T) {
	t.Parallel()

	// A compressed representation written under the plain filename would be
	// served as-is by a static host, with no Content-Encoding to explain it,
	// and the browser would see garbage.
	s, out := newTestDist(t, map[string]string{"index.html.br": "brotli"})

	body, err := os.ReadFile(filepath.Join(out, "index.html"))
	require.NoError(t, err)
	require.Equal(t, s.assets["index.html"].identity.body, body)
}

func TestDistHeadersMatchWhatTheServerSends(t *testing.T) {
	t.Parallel()

	// This is the drift test, and the reason headersFile calls
	// setSecurityHeaders instead of restating the policy: a header added to the
	// server but not to _headers would leave the static deploy less protected
	// than the container, and nothing but a deployed site would say so.
	s, out := newTestDist(t, nil)

	raw, err := os.ReadFile(filepath.Join(out, distHeadersName))
	require.NoError(t, err)
	got := parseHeadersFile(t, string(raw))

	// Headers that describe one response rather than the site's policy. A
	// static host derives each of them per request — Accept-Ranges and Etag
	// come from its own file handling, Content-Type from the extension, Vary
	// from whatever it negotiated — so _headers must not pin them.
	perResponse := []string{"Accept-Ranges", "Content-Length", "Content-Type", "Etag", "Vary"}

	served := get(t, s, "/", nil).Header()
	for name := range served {
		if slices.Contains(perResponse, name) {
			continue
		}
		require.Equal(t, served.Get(name), got.Get(name),
			"%s differs between the served response and %s", name, distHeadersName)
	}

	for _, name := range perResponse {
		require.Empty(t, got.Get(name), "%s is per-response and must not be in %s", name, distHeadersName)
	}
}

func TestDistHeadersAlwaysCarryStrictTransportSecurity(t *testing.T) {
	t.Parallel()

	// -hsts is opt-in when serving, because a developer's browser would pin
	// localhost to HTTPS. A static host is TLS-only, so the output never has
	// that problem and never omits the header.
	out := filepath.Join(t.TempDir(), "dist")
	require.NoError(t, writeDist(newTestSite(t, false, nil), out))

	raw, err := os.ReadFile(filepath.Join(out, distHeadersName))
	require.NoError(t, err)

	// newSite is called with hsts=true by runDist, so go through it rather than
	// asserting on a site built with the flag off.
	require.NotContains(t, string(raw), "Strict-Transport-Security")

	require.Equal(t, 0, runDist(distSourceDir(t), out, slog.New(slog.NewTextHandler(io.Discard, nil))))

	raw, err = os.ReadFile(filepath.Join(out, distHeadersName))
	require.NoError(t, err)
	require.Contains(t, parseHeadersFile(t, string(raw)).Get("Strict-Transport-Security"), "max-age=")
}

func TestRunDistFailsOnAMissingAsset(t *testing.T) {
	t.Parallel()

	// hidden.wasm and wasm_exec.js are build outputs, not committed files.
	// Assembling a site without them must fail rather than publish a site that
	// half works.
	dir := t.TempDir()
	for _, name := range assetNames {
		if name == "hidden.wasm" {
			continue
		}
		writeFile(t, dir, name, "body of "+name)
	}

	out := filepath.Join(t.TempDir(), "dist")
	require.Equal(t, 1, runDist(dir, out, slog.New(slog.NewTextHandler(io.Discard, nil))))

	_, err := os.Stat(out)
	require.ErrorIs(t, err, os.ErrNotExist, "a failed build must not leave a partial site")
}

// distSourceDir writes every allowlisted asset to a temp directory and returns
// it.
func distSourceDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	for _, name := range assetNames {
		writeFile(t, dir, name, "body of "+name)
	}
	return dir
}
