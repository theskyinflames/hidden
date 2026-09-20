// Command specgen renders SPEC.md to an HTML fragment the browser app embeds
// in its Spec tab.
//
// It runs at build time, never at request time, and its output is a static
// asset like any other. That placement is deliberate: cmd/hidden-web is a file
// server on the standard library alone (see DOCKERIZE_AND_DEPLOY.md), so the
// markdown dependency lives here, in a program that never ships, rather than
// in the server or anywhere near the cryptography.
//
// The output is a fragment -- no <html>, <head> or <body> -- because app.js
// injects it into an existing panel. Visiting /spec.html directly therefore
// shows unstyled markup, which is a fair trade for not having to parse a whole
// document back apart in the browser.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

// fileMode matches the other generated assets: readable, not executable.
const fileMode = 0o644

func main() {
	in := flag.String("in", "SPEC.md", "markdown file to render")
	out := flag.String("out", filepath.Join("web", "spec.html"), "HTML fragment to write")
	flag.Parse()

	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "specgen:", err)
		os.Exit(1)
	}
}

func run(in, out string) error {
	src, err := os.ReadFile(in)
	if err != nil {
		return fmt.Errorf("read %s: %w", in, err)
	}

	// GFM for the tables and fenced code SPEC.md is mostly made of, and
	// auto heading IDs so the document's own section links resolve.
	//
	// html.WithUnsafe is deliberately NOT set. Goldmark escapes raw HTML in
	// the source by default, so a stray tag in SPEC.md becomes text rather
	// than markup in a page that also holds a passphrase field.
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(html.WithXHTML()),
	)

	var buf bytes.Buffer
	if err := md.Convert(src, &buf); err != nil {
		return fmt.Errorf("render %s: %w", in, err)
	}

	if err := os.WriteFile(out, buf.Bytes(), fileMode); err != nil {
		return fmt.Errorf("write %s: %w", out, err)
	}
	return nil
}
