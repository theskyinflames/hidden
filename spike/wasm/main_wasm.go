//go:build js && wasm

// Command hidden-wasm is a throwaway spike (see WASM.md) that exposes hide and
// reveal to JavaScript via syscall/js, calling the same CQS app handlers the
// CLI uses. Its purpose is to measure WASM binary size, Argon2 derivation time,
// and memory before committing to the real adapter and the UI — not to be the
// production module.
package main

import (
	"bytes"
	"context"
	"errors"
	"syscall/js"

	"github.com/theskyinflames/hidden/internal/app"
	"github.com/theskyinflames/hidden/internal/lib"
)

func main() {
	js.Global().Set("hiddenHide", js.FuncOf(hide))
	js.Global().Set("hiddenReveal", js.FuncOf(reveal))
	select {} // keep the Go runtime alive so the exported funcs stay callable
}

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

func ok(data []byte, deriveMs int) any {
	return map[string]any{"ok": true, "deriveMs": deriveMs, "data": bytesToJS(data)}
}

func fail(err error) any {
	return map[string]any{"ok": false, "error": err.Error()}
}

// hide(image, secret, seed) -> {ok, deriveMs, data} | {ok:false, error}.
func hide(_ js.Value, args []js.Value) any {
	if len(args) < 3 {
		return fail(errors.New("hide(image, secret, seed) requires 3 arguments"))
	}
	img, err := lib.DecodeImage(bytesFromJS(args[0]))
	if err != nil {
		return fail(err)
	}
	res, err := app.HideHandler{}.Handle(context.Background(), app.HideCommand{
		Carrier: img,
		Secret:  bytesFromJS(args[1]),
		Seed:    bytesFromJS(args[2]),
		Params:  lib.DefaultKDFParams(),
	})
	if err != nil {
		return fail(err)
	}
	var buf bytes.Buffer
	if err := lib.EncodeImage(res.Stego, &buf); err != nil {
		return fail(err)
	}
	return ok(buf.Bytes(), int(res.DeriveDuration.Milliseconds()))
}

// reveal(image, seed) -> {ok, data} | {ok:false, error}.
func reveal(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return fail(errors.New("reveal(image, seed) requires 2 arguments"))
	}
	img, err := lib.DecodeImage(bytesFromJS(args[0]))
	if err != nil {
		return fail(err)
	}
	res, err := app.RevealHandler{}.Handle(context.Background(), app.RevealQuery{
		Stego: img,
		Seed:  bytesFromJS(args[1]),
	})
	if err != nil {
		return fail(err)
	}
	return ok(res.Plaintext, 0)
}
