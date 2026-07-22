package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/lib"
)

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
