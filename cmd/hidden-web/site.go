package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// assetNames is the allowlist of files the site publishes. It is a list rather
// than "whatever is in the directory" so that adding a file to web/ is a
// deliberate act: web/README.md and web/smoke.html live alongside the real
// assets and must never be served.
//
// Every name here must exist at startup, so a missing build output (hidden.wasm
// and wasm_exec.js are produced by `make wasm`, spec.html and about.html by `make docs`, none
// of them committed) fails loudly instead of producing a site that half works.
var assetNames = []string{
	"index.html",
	"spec.html",
	"about.html",
	"styles.css",
	"app.js",
	"i18n.js",
	"hidden.js",
	"hidden.worker.js",
	"hidden.wasm",
	"wasm_exec.js",
}

// contentSecurityPolicy is the reason this program exists rather than a static
// host: 'wasm-unsafe-eval' is required or the browser refuses to compile the
// module, worker-src is required or hidden.worker.js never starts, and
// frame-ancestors cannot be delivered by a <meta> tag at all.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' 'wasm-unsafe-eval'; " +
	"worker-src 'self'; " +
	"connect-src 'self'; " +
	"img-src 'self' blob: data:; " +
	"style-src 'self'; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'none'; " +
	"frame-ancestors 'none'"

// representation is one encoding of an asset: the bytes to write, the
// Content-Encoding they need, and the entity tag identifying them.
type representation struct {
	body     []byte
	encoding string // "" for identity
	etag     string
}

// asset is a published file together with any precompressed siblings.
type asset struct {
	contentType string
	identity    representation
	// encoded holds the precompressed representations in descending order of
	// preference, so picking one is a linear scan. It is empty when the build
	// step that writes .br/.gz files has not run, which is the normal state of
	// a working tree.
	encoded []representation
}

// site serves the published assets from memory. Loading everything at startup
// costs about 6 MB of resident memory and buys three things: no disk I/O per
// request, entity tags computed once, and no filesystem lookup for a
// request-supplied path — a request either names an allowlisted asset or it
// gets a 404.
type site struct {
	assets map[string]asset
	hsts   bool
}

// newSite reads the allowlisted assets out of dir. It fails if any is missing
// or has no recognisable content type.
func newSite(dir string, hsts bool) (*site, error) {
	assets := make(map[string]asset, len(assetNames))
	for _, name := range assetNames {
		a, err := loadAsset(dir, name)
		if err != nil {
			return nil, err
		}
		assets[name] = a
	}
	return &site{assets: assets, hsts: hsts}, nil
}

// loadAsset reads one asset and whatever precompressed siblings sit next to it.
func loadAsset(dir, name string) (asset, error) {
	body, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return asset{}, fmt.Errorf("read asset %s: %w", name, err)
	}

	// Derived from the original extension, never from .br or .gz: the encoding
	// is carried by Content-Encoding, and a brotli-compressed module is still
	// application/wasm.
	contentType := mime.TypeByExtension(filepath.Ext(name))
	if contentType == "" {
		return asset{}, fmt.Errorf("no content type for asset %s", name)
	}

	// One hash per resource, suffixed per encoding. Different encodings are
	// different representations and need distinct tags, but they are all
	// versions of the same bytes, so they share a base.
	sum := sha256.Sum256(body)
	base := hex.EncodeToString(sum[:16])

	a := asset{
		contentType: contentType,
		identity:    representation{body: body, etag: `"` + base + `"`},
	}

	// Preference order: brotli first, then gzip.
	for _, sibling := range []struct{ ext, encoding string }{
		{".br", "br"},
		{".gz", "gzip"},
	} {
		encoded, err := os.ReadFile(filepath.Join(dir, name+sibling.ext))
		if errors.Is(err, fs.ErrNotExist) {
			continue // precompression is a build step, not a requirement
		}
		if err != nil {
			return asset{}, fmt.Errorf("read asset %s%s: %w", name, sibling.ext, err)
		}
		a.encoded = append(a.encoded, representation{
			body:     encoded,
			encoding: sibling.encoding,
			etag:     `"` + base + "-" + sibling.encoding + `"`,
		})
	}

	return a, nil
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Applied to every response, including 404s and 405s: a policy that only
	// covers the happy path is not a policy.
	s.setSecurityHeaders(w.Header())

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if r.URL.Path == "/healthz" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}

	a, ok := s.assets[name]
	if !ok {
		http.NotFound(w, r)
		return
	}

	rep := a.pick(r.Header.Get("Accept-Encoding"))

	// The response body depends on Accept-Encoding, so a shared cache must key
	// on it — without this a cache can hand a brotli body to a client that
	// cannot decode it.
	w.Header().Set("Vary", "Accept-Encoding")
	w.Header().Set("Content-Type", a.contentType)
	w.Header().Set("Etag", rep.etag)
	// The assets are not fingerprinted (hidden.worker.js hardcodes
	// "./hidden.wasm"), so revalidate rather than cache blind. A repeat visitor
	// pays one conditional request and gets a 304 on the 4 MB module.
	w.Header().Set("Cache-Control", "no-cache")
	if rep.encoding != "" {
		w.Header().Set("Content-Encoding", rep.encoding)
	}

	// ServeContent handles If-None-Match against the Etag set above, HEAD, and
	// range requests. The zero modtime suppresses Last-Modified: the entity tag
	// is the only validator worth serving from an in-memory asset.
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(rep.body))
}

// pick returns the best representation the client will accept, falling back to
// the identity encoding.
func (a asset) pick(acceptEncoding string) representation {
	for _, rep := range a.encoded {
		if acceptsEncoding(acceptEncoding, rep.encoding) {
			return rep
		}
	}
	return a.identity
}

// setSecurityHeaders applies the site's response-header policy to h.
//
// It takes an http.Header rather than a ResponseWriter so that the _headers
// file written by -dist can be generated from this same function: a static
// host and the container then cannot disagree about the policy.
func (s *site) setSecurityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), usb=(), payment=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	if s.hsts {
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
}

// acceptsEncoding reports whether an Accept-Encoding header permits enc.
//
// A coding named with q=0 is refused, and "*" supplies the answer for codings
// the header does not name. An absent or empty header means identity only,
// which is why it reports false rather than defaulting to true.
func acceptsEncoding(header, enc string) bool {
	wildcard := false
	for spec := range strings.SplitSeq(header, ",") {
		coding, params, _ := strings.Cut(spec, ";")
		coding = strings.TrimSpace(coding)
		if coding == "" {
			continue
		}

		acceptable := qualityValue(params) > 0
		if strings.EqualFold(coding, enc) {
			return acceptable
		}
		if coding == "*" {
			wildcard = acceptable
		}
	}
	return wildcard
}

// qualityValue extracts the q parameter from an Accept-Encoding element,
// defaulting to 1 when absent or unparseable.
func qualityValue(params string) float64 {
	for param := range strings.SplitSeq(params, ";") {
		key, value, found := strings.Cut(param, "=")
		if !found || !strings.EqualFold(strings.TrimSpace(key), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return 1
		}
		return q
	}
	return 1
}
