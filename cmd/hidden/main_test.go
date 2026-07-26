package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/lib"
)

func TestStripOneTrailingNewline(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		in   string
		want string
	}{
		{"lf", "seed phrase\n", "seed phrase"},
		{"crlf", "seed phrase\r\n", "seed phrase"},
		{"lone cr", "seed phrase\r", "seed phrase"},
		{"no trailing newline", "seed phrase", "seed phrase"},
		{"only one of several newlines", "seed phrase\n\n", "seed phrase\n"},
		{"preserves trailing spaces", "seed phrase  \n", "seed phrase  "},
		{"preserves interior newlines", "line1\nline2\n", "line1\nline2"},
		{"empty", "", ""},
		{"just a newline", "\n", ""},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, string(stripOneTrailingNewline([]byte(tc.in))))
		})
	}
}

func TestCheckTextSource(t *testing.T) {
	t.Parallel()

	require.Error(t, checkTextSource("inline secret", false), "-text without -unsafe-text must be refused")
	require.NoError(t, checkTextSource("inline secret", true), "-text with -unsafe-text is allowed")
	require.NoError(t, checkTextSource("", false), "no -text is fine")
	require.NoError(t, checkTextSource("", true), "-unsafe-text without -text is harmless")
}

func TestCheckOutputPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	in := filepath.Join(dir, "cover.png")
	require.NoError(t, os.WriteFile(in, []byte("carrier"), 0o600))
	existing := filepath.Join(dir, "existing.png")
	require.NoError(t, os.WriteFile(existing, []byte("prior"), 0o600))
	fresh := filepath.Join(dir, "fresh.png")

	t.Run("refuses in == out regardless of force", func(t *testing.T) {
		t.Parallel()
		require.Error(t, checkOutputPath(in, in, false))
		require.Error(t, checkOutputPath(in, in, true))
	})

	t.Run("refuses in == out across relative and absolute paths", func(t *testing.T) {
		t.Parallel()
		require.Error(t, checkOutputPath("./a/../cover.png", "cover.png", false))
	})

	t.Run("refuses existing out without force", func(t *testing.T) {
		t.Parallel()
		require.Error(t, checkOutputPath(in, existing, false))
	})

	t.Run("allows existing out with force", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, checkOutputPath(in, existing, true))
	})

	t.Run("allows a fresh out path", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, checkOutputPath(in, fresh, false))
	})
}

func TestArgonParamsFromFlags(t *testing.T) {
	t.Parallel()

	t.Run("converts MiB to KiB and validates", func(t *testing.T) {
		t.Parallel()
		p, err := argonParamsFromFlags(256, 3, 4)
		require.NoError(t, err)
		require.Equal(t, uint32(256*1024), p.Memory)
		require.Equal(t, uint32(3), p.Time)
		require.Equal(t, uint8(4), p.Threads)
		require.NoError(t, p.Validate())
	})

	t.Run("defaults match lib defaults", func(t *testing.T) {
		t.Parallel()
		def := lib.DefaultKDFParams()
		p, err := argonParamsFromFlags(uint(def.Memory)/1024, uint(def.Time), uint(def.Threads))
		require.NoError(t, err)
		require.Equal(t, def, p)
	})

	testCases := []struct {
		name                        string
		memMiB, timePasses, threads uint
	}{
		{"zero memory", 0, 3, 4},
		{"memory over cap", maxArgonMemoryMiB + 1, 3, 4},
		{"zero threads", 256, 3, 0},
		{"threads over 255", 256, 3, 256},
		{"zero time", 256, 0, 4},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := argonParamsFromFlags(tc.memMiB, tc.timePasses, tc.threads)
			require.Error(t, err)
		})
	}
}
