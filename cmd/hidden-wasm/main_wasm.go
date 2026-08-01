//go:build js && wasm

// Command hidden-wasm is the browser adapter: a thin syscall/js boundary over
// the CQS app handlers the CLI also uses (see WASM.md / WASM_API.md). It adds no
// hide/reveal logic — it converts bytes across the JS↔Go boundary, builds an
// app.HideCommand / app.RevealQuery, calls app.HideHandler / app.RevealHandler,
// and renders the result back to JavaScript.
//
// This is the raw, synchronous "Layer 2" of the frozen contract, meant to run
// inside a Web Worker (Argon2 is ~7× slower than native and would freeze the
// UI thread). The Promise-returning hidden.hide / hidden.reveal the UI actually
// imports is a small JS wrapper around these exports, defined with the Worker
// harness — not here.
//
// The JS-independent core (error→code mapping, param building, the result
// shapes) lives in mapping.go so it is unit-tested on the host; this file is
// only the js.Value marshalling around it.
//
// Build: GOOS=js GOARCH=wasm go build -o hidden.wasm ./cmd/hidden-wasm
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"syscall/js"
	"time"

	"github.com/theskyinflames/hidden/internal/app"
	"github.com/theskyinflames/hidden/internal/lib"
)

func main() {
	js.Global().Set("hiddenHide", js.FuncOf(hide))
	js.Global().Set("hiddenReveal", js.FuncOf(reveal))
	js.Global().Set("hiddenCapacity", js.FuncOf(capacity))
	select {} // keep the Go runtime alive so the exported funcs stay callable
}

// capacity(image, opts?) -> {ok:true, maxBytes} | {ok:false, code, message}.
// maxBytes is the largest secret (plaintext) that hide can embed in image after
// applying opts.maxDimension — so the UI can show a live limit before hiding.
func capacity(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return fail("INVALID_ARGS", "capacity(image, opts?) requires an image")
	}
	img, err := decode(args[0])
	if err != nil {
		return failErr(err)
	}
	img = lib.Downscale(img, maxDimFromOpts(argAt(args, 1)))
	return map[string]any{"ok": true, "maxBytes": lib.MaxSecretBytes(img)}
}

// hide(image, secret, seed, opts?) -> {ok:true, data, deriveMs}
//
//	| {ok:false, code, message}.
func hide(_ js.Value, args []js.Value) any {
	if len(args) < 3 {
		return fail("INVALID_ARGS", "hide(image, secret, seed, opts?) requires at least 3 arguments")
	}

	img, err := decode(args[0])
	if err != nil {
		return failErr(err)
	}

	maxDim, params, err := parseHideOpts(argAt(args, 3))
	if err != nil {
		return fail("INVALID_ARGS", err.Error())
	}
	img = lib.Downscale(img, maxDim)

	secret := bytesFromJS(args[1])
	defer lib.Wipe(secret)
	seed := bytesFromJS(args[2])
	defer lib.Wipe(seed)

	res, err := app.HideHandler{}.Handle(context.Background(), app.HideCommand{
		Carrier: img,
		Secret:  secret,
		Seed:    seed,
		Params:  params,
	})
	if err != nil {
		return failErr(err)
	}

	var buf bytes.Buffer
	if err := lib.EncodeImage(res.Stego, &buf); err != nil {
		return failErr(err)
	}
	return ok(buf.Bytes(), int(res.DeriveDuration.Milliseconds()))
}

// reveal(image, seed) -> {ok:true, data, deriveMs} | {ok:false, code, message}.
func reveal(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return fail("INVALID_ARGS", "reveal(image, seed) requires 2 arguments")
	}

	img, err := decode(args[0])
	if err != nil {
		return failErr(err)
	}

	seed := bytesFromJS(args[1])
	defer lib.Wipe(seed)

	start := time.Now()
	res, err := app.RevealHandler{}.Handle(context.Background(), app.RevealQuery{
		Stego: img,
		Seed:  seed,
	})
	if err != nil {
		return failErr(err)
	}
	// deriveMs is advisory here (measured around Handle, not just derivation);
	// the frozen contract lets reveal report it for progress/telemetry.
	return ok(res.Plaintext, int(time.Since(start).Milliseconds()))
}

// decode turns a JS Uint8Array of image bytes into a decoded NRGBA, mapping the
// two decode failure modes to their contract codes: an out-of-bounds carrier
// stays ErrImageTooLarge (IMAGE_TOO_LARGE), any other decode failure becomes
// errDecode (DECODE).
func decode(v js.Value) (*image.NRGBA, error) {
	img, err := lib.DecodeImage(bytesFromJS(v))
	if err != nil {
		if errors.Is(err, lib.ErrImageTooLarge) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", errDecode, err)
	}
	return img, nil
}

// parseHideOpts reads the optional HideOpts object, extracts maxDimension and
// the argon numbers (falling back to lib.DefaultKDFParams for missing fields),
// and delegates validation to buildParams.
func parseHideOpts(opts js.Value) (maxDim int, params lib.KDFParams, err error) {
	def := lib.DefaultKDFParams()
	memMiB := def.Memory / 1024
	timePasses := def.Time
	threads := uint32(def.Threads)
	maxDim = maxDimFromOpts(opts)

	if opts.Type() == js.TypeObject {
		if a := opts.Get("argon"); a.Type() == js.TypeObject {
			if v := a.Get("memoryMiB"); v.Type() == js.TypeNumber {
				memMiB = uint32(v.Int())
			}
			if v := a.Get("time"); v.Type() == js.TypeNumber {
				timePasses = uint32(v.Int())
			}
			if v := a.Get("threads"); v.Type() == js.TypeNumber {
				threads = uint32(v.Int())
			}
		}
	}

	params, err = buildParams(memMiB, timePasses, threads)
	return maxDim, params, err
}

// --- JS boundary helpers ---

// bytesFromJS copies a JS Uint8Array into a fresh Go byte slice.
func bytesFromJS(v js.Value) []byte {
	b := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(b, v)
	return b
}

// bytesToJS copies a Go byte slice into a new JS Uint8Array.
func bytesToJS(b []byte) js.Value {
	a := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(a, b)
	return a
}

// maxDimFromOpts reads opts.maxDimension (0 / absent = no downscale).
func maxDimFromOpts(opts js.Value) int {
	if opts.Type() == js.TypeObject {
		if md := opts.Get("maxDimension"); md.Type() == js.TypeNumber {
			return md.Int()
		}
	}
	return 0
}

// argAt returns args[i] or a JS undefined value when i is out of range, so
// optional trailing arguments can be probed with .Type().
func argAt(args []js.Value, i int) js.Value {
	if i < len(args) {
		return args[i]
	}
	return js.Undefined()
}

// ok is the frozen success result. It lives here (not mapping.go) because it
// marshals bytes into a JS Uint8Array.
func ok(data []byte, deriveMs int) map[string]any {
	return map[string]any{"ok": true, "data": bytesToJS(data), "deriveMs": deriveMs}
}
