package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// newTestSite builds a site over a temp directory holding every allowlisted
// asset, plus whatever extra files the test names (precompressed siblings, or
// files that must not be served).
func newTestSite(t *testing.T, hsts bool, extra map[string]string) *site {
	t.Helper()

	dir := t.TempDir()
	for _, name := range assetNames {
		writeFile(t, dir, name, "body of "+name)
	}
	for name, body := range extra {
		writeFile(t, dir, name, body)
	}

	s, err := newSite(dir, hsts)
	require.NoError(t, err)
	return s
}

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600))
}

// get issues a GET through the handler, optionally setting request headers.
func get(t *testing.T, s *site, path string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, values := range header {
		for _, v := range values {
			req.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestNewSiteRequiresEveryAllowlistedAsset(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, name := range assetNames {
		if name == "hidden.wasm" {
			continue // the build output `make wasm` produces
		}
		writeFile(t, dir, name, "body")
	}

	_, err := newSite(dir, false)
	require.ErrorContains(t, err, "hidden.wasm",
		"a missing build output must fail loudly, not serve a half-working site")
}

func TestSiteServesIndexAtRoot(t *testing.T) {
	t.Parallel()

	s := newTestSite(t, false, nil)

	for _, path := range []string{"/", "/index.html"} {
		t.Run(path, func(t *testing.T) {
			rec := get(t, s, path, nil)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, "body of index.html", rec.Body.String())
			require.Equal(t, "text/html; charset=utf-8", rec.Header().Get("Content-Type"))
		})
	}
}

func TestSiteServesWasmWithItsOwnContentType(t *testing.T) {
	t.Parallel()

	// application/wasm comes from Go's builtin MIME table rather than
	// /etc/mime.types, which is what makes it resolve inside a distroless image
	// that has no such file.
	rec := get(t, newTestSite(t, false, nil), "/hidden.wasm", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "application/wasm", rec.Header().Get("Content-Type"))
}

func TestSiteRejectsAnythingOutsideTheAllowlist(t *testing.T) {
	t.Parallel()

	s := newTestSite(t, false, map[string]string{
		"README.md":  "developer notes, not for the public site",
		"smoke.html": "throwaway harness",
	})

	testCases := []struct {
		name string
		path string
	}{
		{"a real file in the directory that is not allowlisted", "/README.md"},
		{"the gitignored smoke harness", "/smoke.html"},
		{"a file that does not exist", "/nope.js"},
		{"a subdirectory path", "/assets/app.js"},
		{"a traversal attempt", "/../go.mod"},
		{"an encoded traversal attempt", "/%2e%2e/go.mod"},
		{"a precompressed sibling requested directly", "/app.js.br"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, http.StatusNotFound, get(t, s, tc.path, nil).Code)
		})
	}
}

func TestSiteNegotiatesContentEncoding(t *testing.T) {
	t.Parallel()

	s := newTestSite(t, false, map[string]string{
		"hidden.wasm.br": "brotli bytes",
		"hidden.wasm.gz": "gzip bytes",
	})

	testCases := []struct {
		name           string
		acceptEncoding string
		wantEncoding   string
		wantBody       string
	}{
		{"no header at all", "", "", "body of hidden.wasm"},
		{"brotli preferred over gzip", "gzip, br", "br", "brotli bytes"},
		{"gzip when brotli is not offered", "gzip", "gzip", "gzip bytes"},
		{"identity when neither is offered", "deflate", "", "body of hidden.wasm"},
		{"brotli refused with q=0 falls back to gzip", "br;q=0, gzip", "gzip", "gzip bytes"},
		{"both refused falls back to identity", "br;q=0, gzip;q=0", "", "body of hidden.wasm"},
		{"wildcard takes brotli", "*", "br", "brotli bytes"},
		{"explicit beats wildcard", "*, br;q=0", "gzip", "gzip bytes"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			header := http.Header{}
			if tc.acceptEncoding != "" {
				header.Set("Accept-Encoding", tc.acceptEncoding)
			}
			rec := get(t, s, "/hidden.wasm", header)

			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, tc.wantBody, rec.Body.String())
			require.Equal(t, tc.wantEncoding, rec.Header().Get("Content-Encoding"))

			// The encoding is carried by Content-Encoding; the media type is
			// still that of the original file, never of the .br or .gz wrapper.
			require.Equal(t, "application/wasm", rec.Header().Get("Content-Type"))
			require.Equal(t, "Accept-Encoding", rec.Header().Get("Vary"),
				"a shared cache must key on Accept-Encoding or it will serve brotli to a client that cannot read it")
		})
	}
}

func TestSiteServesIdentityWhenNothingIsPrecompressed(t *testing.T) {
	t.Parallel()

	// The normal state of a working tree: `make wasm` produces the module but
	// not the .br/.gz siblings, which only the image build writes.
	rec := get(t, newTestSite(t, false, nil), "/app.js", http.Header{"Accept-Encoding": {"br, gzip"}})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, rec.Header().Get("Content-Encoding"))
	require.Equal(t, "body of app.js", rec.Body.String())
}

func TestSiteConditionalRequestRevalidates(t *testing.T) {
	t.Parallel()

	s := newTestSite(t, false, map[string]string{"hidden.wasm.br": "brotli bytes"})

	first := get(t, s, "/hidden.wasm", http.Header{"Accept-Encoding": {"br"}})
	require.Equal(t, http.StatusOK, first.Code)
	require.Equal(t, "no-cache", first.Header().Get("Cache-Control"))

	etag := first.Header().Get("Etag")
	require.NotEmpty(t, etag)

	second := get(t, s, "/hidden.wasm", http.Header{
		"Accept-Encoding": {"br"},
		"If-None-Match":   {etag},
	})
	require.Equal(t, http.StatusNotModified, second.Code)
	require.Empty(t, second.Body.String())
}

func TestSiteEncodingsHaveDistinctEntityTags(t *testing.T) {
	t.Parallel()

	s := newTestSite(t, false, map[string]string{"hidden.wasm.br": "brotli bytes"})

	identity := get(t, s, "/hidden.wasm", nil).Header().Get("Etag")
	brotli := get(t, s, "/hidden.wasm", http.Header{"Accept-Encoding": {"br"}}).Header().Get("Etag")

	require.NotEmpty(t, identity)
	require.NotEqual(t, identity, brotli,
		"different encodings are different representations and must not share an entity tag")
}

func TestSiteSecurityHeaders(t *testing.T) {
	t.Parallel()

	want := map[string]string{
		"Content-Security-Policy":    contentSecurityPolicy,
		"X-Content-Type-Options":     "nosniff",
		"Referrer-Policy":            "no-referrer",
		"Cross-Origin-Opener-Policy": "same-origin",
		"Permissions-Policy":         "camera=(), microphone=(), geolocation=(), usb=(), payment=()",
	}

	s := newTestSite(t, false, nil)

	// Every response carries them, not just the ones that succeed.
	for _, path := range []string{"/", "/hidden.wasm", "/healthz", "/nope.js"} {
		t.Run(path, func(t *testing.T) {
			rec := get(t, s, path, nil)
			for header, value := range want {
				require.Equal(t, value, rec.Header().Get(header), header)
			}
		})
	}
}

func TestSiteContentSecurityPolicyCoversWasmAndWorkers(t *testing.T) {
	t.Parallel()

	// Both are load-bearing: without 'wasm-unsafe-eval' the browser refuses to
	// compile the module, and without worker-src hidden.worker.js never starts.
	// Either omission breaks the app in a browser and nowhere else.
	require.Contains(t, contentSecurityPolicy, "'wasm-unsafe-eval'")
	require.Contains(t, contentSecurityPolicy, "worker-src 'self'")
	require.Contains(t, contentSecurityPolicy, "frame-ancestors 'none'")
}

func TestSiteStrictTransportSecurityIsOptIn(t *testing.T) {
	t.Parallel()

	// Sending HSTS over plain HTTP pins a developer's browser to HTTPS for
	// localhost, so it must stay off unless asked for.
	off := get(t, newTestSite(t, false, nil), "/", nil)
	require.Empty(t, off.Header().Get("Strict-Transport-Security"))

	on := get(t, newTestSite(t, true, nil), "/", nil)
	require.Equal(t, "max-age=31536000; includeSubDomains", on.Header().Get("Strict-Transport-Security"))
}

func TestSiteHealthz(t *testing.T) {
	t.Parallel()

	rec := get(t, newTestSite(t, false, nil), "/healthz", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "ok\n", rec.Body.String())
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
}

func TestSiteRejectsWriteMethods(t *testing.T) {
	t.Parallel()

	s := newTestSite(t, false, nil)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(method, "/", nil)
			rec := httptest.NewRecorder()
			s.ServeHTTP(rec, req)

			require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
			require.Equal(t, "GET, HEAD", rec.Header().Get("Allow"))
		})
	}
}

func TestSiteHeadReturnsHeadersWithoutBody(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodHead, "/index.html", nil)
	rec := httptest.NewRecorder()
	newTestSite(t, false, nil).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "text/html; charset=utf-8", rec.Header().Get("Content-Type"))
	require.Empty(t, rec.Body.String())
}

func TestAcceptsEncoding(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		header string
		enc    string
		want   bool
	}{
		{"empty header accepts nothing", "", "br", false},
		{"exact match", "br", "br", true},
		{"one of several", "gzip, deflate, br", "br", true},
		{"absent coding", "gzip, deflate", "br", false},
		{"case insensitive", "BR", "br", true},
		{"surrounding whitespace", "  gzip ,  br  ", "br", true},
		{"quality above zero", "br;q=0.5", "br", true},
		{"quality of zero is a refusal", "br;q=0", "br", false},
		{"quality of zero point zero is a refusal", "br;q=0.0", "br", false},
		{"wildcard covers unnamed codings", "*", "br", true},
		{"wildcard with quality zero refuses", "*;q=0", "br", false},
		{"explicit refusal beats a permissive wildcard", "*, br;q=0", "br", false},
		{"explicit acceptance beats a refusing wildcard", "*;q=0, br", "br", true},
		{"unparseable quality is treated as accepted", "br;q=banana", "br", true},
		{"other parameters do not confuse the quality", "br;a=b;q=0", "br", false},
		{"gzip is matched independently", "gzip, deflate", "gzip", true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, acceptsEncoding(tc.header, tc.enc))
		})
	}
}
