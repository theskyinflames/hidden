package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/lib"
)

// writeCarrier writes a w×h noisy PNG to dir and returns its path.
func writeCarrier(t *testing.T, dir string, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 13), B: uint8(x ^ y), A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	path := filepath.Join(dir, "carrier.png")
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o600))
	return path
}

// cheapForm returns a complete Hide form with the cheapest valid Argon2 cost,
// so round-trip tests don't spend 256 MiB and a second per case.
func cheapForm(carrier, output string) hideForm {
	f := newHideForm()
	f.Carrier = carrier
	f.Output = output
	f.Secret = "correct horse battery staple"
	f.Seed = "s3cr3t seed"
	f.Confirm = "s3cr3t seed"
	f.ArgonMemMiB = "1"
	f.ArgonTime = "1"
	f.ArgonThreads = "1"
	return f
}

func TestHideFormRequest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	carrier := writeCarrier(t, dir, 8, 8)
	existing := filepath.Join(dir, "existing.png")
	require.NoError(t, os.WriteFile(existing, []byte("x"), 0o600))

	testCases := []struct {
		name    string
		mutate  func(*hideForm)
		wantErr string
	}{
		{"valid", func(*hideForm) {}, ""},
		{"no carrier", func(f *hideForm) { f.Carrier = " " }, "choose a carrier image"},
		{"output is the carrier", func(f *hideForm) { f.Output = carrier }, "must differ from the carrier"},
		{"output exists", func(f *hideForm) { f.Output = existing }, "already exists"},
		{"output exists with overwrite", func(f *hideForm) { f.Output = existing; f.Overwrite = true }, ""},
		{"empty secret", func(f *hideForm) { f.Secret = "" }, "secret is empty"},
		{"empty seed", func(f *hideForm) { f.Seed, f.Confirm = "", "" }, "enter a seed"},
		{"seeds differ", func(f *hideForm) { f.Confirm = "other" }, "do not match"},
		{"bad max dimension", func(f *hideForm) { f.MaxDimension = "-1" }, "max dimension"},
		{"memory too large", func(f *hideForm) { f.ArgonMemMiB = "5000" }, "Argon2 memory"},
		{"threads not a number", func(f *hideForm) { f.ArgonThreads = "four" }, "Argon2 threads"},
		{"zero passes", func(f *hideForm) { f.ArgonTime = "0" }, "Argon2 passes"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := cheapForm(carrier, filepath.Join(dir, "out.png"))
			tc.mutate(&f)

			req, err := f.request()
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []byte(f.Secret), req.secret)
			require.Equal(t, []byte(f.Seed), req.seed)
		})
	}
}

func TestHideFormDefaults(t *testing.T) {
	t.Parallel()
	f := newHideForm()
	f.ArgonMemMiB, f.ArgonTime, f.ArgonThreads = "", "", ""

	params, err := f.kdfParams()
	require.NoError(t, err)
	require.Equal(t, lib.DefaultKDFParams(), params, "blank Argon2 fields fall back to the CLI defaults")

	require.Equal(t, filepath.Join("pics", "cat.hddn.png"), hideForm{Carrier: filepath.Join("pics", "cat.jpg")}.outputPath())
	require.Equal(t, "chosen.png", hideForm{Carrier: "cat.jpg", Output: " chosen.png "}.outputPath())
	require.Empty(t, hideForm{}.outputPath())
}

func TestHideRevealRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	carrier := writeCarrier(t, dir, 64, 64)
	f := cheapForm(carrier, "")

	req, err := f.request()
	require.NoError(t, err)
	defer req.wipe()
	out, err := hide(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "carrier.hddn.png"), out.output)

	plaintext, err := reveal(context.Background(), revealRequest{stego: out.output, seed: []byte(f.Seed)})
	require.NoError(t, err)
	require.Equal(t, f.Secret, string(plaintext))

	_, err = reveal(context.Background(), revealRequest{stego: out.output, seed: []byte("wrong")})
	require.ErrorIs(t, err, lib.ErrWrongSeed)

	_, err = hide(context.Background(), req)
	require.ErrorContains(t, err, "already exists", "a second hide must not clobber the first output")
}

func TestHideCarrierTooSmall(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := cheapForm(writeCarrier(t, dir, 64, 64), filepath.Join(dir, "out.png"))
	f.MaxDimension = "8"

	req, err := f.request()
	require.NoError(t, err)
	defer req.wipe()
	_, err = hide(context.Background(), req)
	require.ErrorContains(t, err, "too small for this secret")
	require.NoFileExists(t, filepath.Join(dir, "out.png"))
}

func TestRevealFormRequest(t *testing.T) {
	t.Parallel()

	_, err := revealForm{Seed: "x"}.request()
	require.ErrorContains(t, err, "choose an image")

	_, err = revealForm{Stego: "a.png"}.request()
	require.ErrorContains(t, err, "enter the seed")

	req, err := revealForm{Stego: " a.png ", Seed: "x"}.request()
	require.NoError(t, err)
	require.Equal(t, revealRequest{stego: "a.png", seed: []byte("x")}, req)
}
