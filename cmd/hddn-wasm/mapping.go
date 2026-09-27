// This file holds the JS-independent core of the adapter — error→code mapping,
// the frozen {ok:false, code, message} result shape, and Argon2 param building.
// It carries no build tag so it compiles and is unit-tested on the host
// toolchain; main_wasm.go supplies only the syscall/js marshalling around it.
package main

import (
	"errors"
	"fmt"

	"github.com/theskyinflames/hidden/internal/lib"
)

// maxArgonMemoryMiB caps opts.argon.memoryMiB so the MiB→KiB conversion can't
// overflow uint32. Mirrors the CLI's -argon-memory bound.
const maxArgonMemoryMiB = 4096

// webDefaultMemoryMiB is the Argon2id memory the browser adapter uses by
// default, half the CLI's 256 MiB. The lower footprint keeps peak WASM memory
// (~memory + overhead) survivable on future mobile browsers, where a single
// 256 MiB buffer risks the tab being killed. Reveal re-derives with the params
// stored in each image's header (H2/H4), so this choice only sets the strength
// of newly hidden browser images and never breaks decoding anywhere.
const webDefaultMemoryMiB = 128

// webDefaultKDFParams returns the browser adapter's default Argon2id params.
//
// It halves memory vs the CLI default (256 → 128 MiB) but doubles time so the
// memory×time work — the brute-force cost — matches the CLI default, keeping
// derivation wallet-grade and roughly the same latency while cutting the peak
// memory footprint. 128 MiB also stays well above RFC 9106's memory-constrained
// profile (64 MiB). Mobile UI/testing is deferred; this is the forward-
// compatible default so images made now stay revealable on a future phone.
func webDefaultKDFParams() lib.KDFParams {
	cli := lib.DefaultKDFParams()
	scale := (cli.Memory / 1024) / webDefaultMemoryMiB // 256/128 = 2
	return lib.KDFParams{
		Time:    cli.Time * scale, // 3 → 6, keeping memory×time constant
		Memory:  webDefaultMemoryMiB * 1024,
		Threads: cli.Threads,
		KeyLen:  cli.KeyLen,
	}
}

// errDecode marks "these bytes aren't a valid PNG/JPEG" so it maps to the
// contract's DECODE code. lib has no decode sentinel (decode failures are
// wrapped strings), so decode() tags them here, keeping ErrImageTooLarge — the
// one bounded-decode sentinel — distinct.
var errDecode = errors.New("bytes are not a valid PNG or JPEG image")

// buildParams turns the (already extracted) opts.argon numbers into validated
// KDFParams, matching the CLI's bounds so an unusable cost surfaces as a clear
// error rather than a panic deeper in. memMiB is MiB (converted to KiB); KeyLen
// stays at the default.
func buildParams(memMiB, timePasses, threads uint32) (lib.KDFParams, error) {
	if memMiB < 1 || memMiB > maxArgonMemoryMiB {
		return lib.KDFParams{}, fmt.Errorf("argon.memoryMiB must be between 1 and %d MiB, got %d", maxArgonMemoryMiB, memMiB)
	}
	if threads < 1 || threads > 255 {
		return lib.KDFParams{}, fmt.Errorf("argon.threads must be between 1 and 255, got %d", threads)
	}
	params := lib.KDFParams{
		Time:    timePasses,
		Memory:  memMiB * 1024,
		Threads: uint8(threads),
		KeyLen:  lib.DefaultKDFParams().KeyLen,
	}
	if err := params.Validate(); err != nil {
		return lib.KDFParams{}, err
	}
	return params, nil
}

// fail is the frozen {ok:false, code, message} result object.
func fail(code, message string) map[string]any {
	return map[string]any{"ok": false, "code": code, "message": message}
}

// failErr maps a Go error to the frozen {code, message} shape. For WRONG_SEED it
// pins the canonical unified message, preserving the no-oracle property: a wrong
// seed and a tampered image are indistinguishable to the caller.
func failErr(err error) map[string]any {
	code := errorCode(err)
	if code == "WRONG_SEED" {
		return fail(code, lib.ErrWrongSeed.Error())
	}
	return fail(code, err.Error())
}

// errorCode maps a lib sentinel (or errDecode) to its stable contract code; see
// WASM_API.md. Anything unrecognised is INTERNAL.
func errorCode(err error) string {
	switch {
	case errors.Is(err, lib.ErrWrongSeed):
		return "WRONG_SEED"
	case errors.Is(err, lib.ErrUnknownFormat):
		return "UNKNOWN_FORMAT"
	case errors.Is(err, lib.ErrUnsupportedVersion):
		return "UNSUPPORTED_VERSION"
	case errors.Is(err, lib.ErrCapacity):
		return "CAPACITY"
	case errors.Is(err, lib.ErrImageTooLarge):
		return "IMAGE_TOO_LARGE"
	case errors.Is(err, errDecode):
		return "DECODE"
	default:
		return "INTERNAL"
	}
}
