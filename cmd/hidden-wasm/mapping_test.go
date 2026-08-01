package main

import (
	"fmt"
	"testing"

	"github.com/theskyinflames/hidden/internal/lib"
)

func TestErrorCode(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"wrong seed", lib.ErrWrongSeed, "WRONG_SEED"},
		{"unknown format", lib.ErrUnknownFormat, "UNKNOWN_FORMAT"},
		{"unsupported version", lib.ErrUnsupportedVersion, "UNSUPPORTED_VERSION"},
		{"capacity", lib.ErrCapacity, "CAPACITY"},
		{"image too large", lib.ErrImageTooLarge, "IMAGE_TOO_LARGE"},
		{"decode", errDecode, "DECODE"},
		// Wrapped sentinels must still map (errors.Is), as the handlers wrap.
		{"wrapped capacity", fmt.Errorf("embed: %w", lib.ErrCapacity), "CAPACITY"},
		{"wrapped decode", fmt.Errorf("%w: bad png", errDecode), "DECODE"},
		{"unrecognised", fmt.Errorf("something else"), "INTERNAL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := errorCode(tt.err); got != tt.want {
				t.Errorf("errorCode(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}

// The no-oracle property: WRONG_SEED always reports the canonical unified
// message, never a wrapped detail that could distinguish wrong-seed from
// tampering.
func TestFailErrPinsWrongSeedMessage(t *testing.T) {
	got := failErr(fmt.Errorf("open failed: %w", lib.ErrWrongSeed))
	if got["code"] != "WRONG_SEED" {
		t.Fatalf("code = %v, want WRONG_SEED", got["code"])
	}
	if got["message"] != lib.ErrWrongSeed.Error() {
		t.Errorf("message = %q, want %q (canonical, no wrapped detail)", got["message"], lib.ErrWrongSeed.Error())
	}
	if got["ok"] != false {
		t.Errorf("ok = %v, want false", got["ok"])
	}
}

func TestFailErrPassesThroughOtherMessages(t *testing.T) {
	got := failErr(lib.ErrCapacity)
	if got["code"] != "CAPACITY" {
		t.Fatalf("code = %v, want CAPACITY", got["code"])
	}
	if got["message"] != lib.ErrCapacity.Error() {
		t.Errorf("message = %q, want %q", got["message"], lib.ErrCapacity.Error())
	}
}

func TestBuildParams(t *testing.T) {
	def := lib.DefaultKDFParams()

	t.Run("defaults map through", func(t *testing.T) {
		p, err := buildParams(def.Memory/1024, def.Time, uint32(def.Threads))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p != def {
			t.Errorf("params = %+v, want default %+v", p, def)
		}
	})

	t.Run("MiB converts to KiB", func(t *testing.T) {
		p, err := buildParams(64, 2, 2)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.Memory != 64*1024 {
			t.Errorf("Memory = %d KiB, want %d", p.Memory, 64*1024)
		}
		if p.KeyLen != def.KeyLen {
			t.Errorf("KeyLen = %d, want default %d", p.KeyLen, def.KeyLen)
		}
	})

	invalid := []struct {
		name                    string
		memMiB, timePasses, thr uint32
	}{
		{"zero memory", 0, 3, 4},
		{"memory over cap", maxArgonMemoryMiB + 1, 3, 4},
		{"zero threads", 256, 3, 0},
		{"threads over 255", 256, 3, 256},
		{"zero time", 256, 0, 4},
	}
	for _, tt := range invalid {
		t.Run("rejects "+tt.name, func(t *testing.T) {
			if _, err := buildParams(tt.memMiB, tt.timePasses, tt.thr); err == nil {
				t.Errorf("buildParams(%d,%d,%d) = nil error, want rejection", tt.memMiB, tt.timePasses, tt.thr)
			}
		})
	}
}
