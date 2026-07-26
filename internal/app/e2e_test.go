package app_test

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/app"
	"github.com/theskyinflames/hidden/internal/lib"
)

// These end-to-end tests exercise the full stack the way cmd/hidden does: the
// real HideHandler/RevealHandler orchestration plus lib's PNG/JPEG file I/O.
// They live in the app layer (rather than duplicating the crypto+stego sequence
// in a lib test helper) so the test depends downward on lib, not the other way
// around.

// hideStego runs the real hide command over a carrier and returns the stego
// image.
func hideStego(t *testing.T, carrier *image.NRGBA, seed string, secret []byte) *image.NRGBA {
	t.Helper()
	res, err := app.HideHandler{}.Handle(context.Background(), app.HideCommand{
		Carrier: carrier,
		Secret:  secret,
		Seed:    []byte(seed),
		Params:  fastParams(),
	})
	require.NoError(t, err)
	return res.Stego
}

// revealSecret runs the real reveal query and returns the recovered plaintext.
func revealSecret(t *testing.T, stego *image.NRGBA, seed string) ([]byte, error) {
	t.Helper()
	res, err := app.RevealHandler{}.Handle(context.Background(), app.RevealQuery{
		Stego: stego,
		Seed:  []byte(seed),
	})
	return res.Plaintext, err
}

func TestE2EHideRevealThroughPNGFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, lib.SaveImage(newTestImage(200, 150), filepath.Join(dir, "cover.png")))

	loaded, err := lib.LoadImage(filepath.Join(dir, "cover.png"))
	require.NoError(t, err)

	secret := []byte("abandon ability able about above absent absorb abstract absurd abuse access accident")
	stego := hideStego(t, loaded, "correct horse battery staple", secret)

	out := filepath.Join(dir, "secret.png")
	require.NoError(t, lib.SaveImage(stego, out))

	reloaded, err := lib.LoadImage(out)
	require.NoError(t, err)

	got, err := revealSecret(t, reloaded, "correct horse battery staple")
	require.NoError(t, err)
	require.Equal(t, secret, got)
}

func TestE2EDownscaledCarrierRoundTrip(t *testing.T) {
	t.Parallel()

	// Downscaling the cover (as cmd/hidden does for -max-dimension) happens
	// before hiding; the reduced-resolution stego must still round-trip.
	carrier := lib.Downscale(newTestImage(600, 400), 200)
	require.Equal(t, 200, carrier.Bounds().Dx())
	require.Equal(t, 133, carrier.Bounds().Dy())

	secret := []byte("survives a downscaled carrier")
	stego := hideStego(t, carrier, "downscale seed", secret)

	got, err := revealSecret(t, stego, "downscale seed")
	require.NoError(t, err)
	require.Equal(t, secret, got)
}

func TestE2EHideRevealFromJPEGCarrier(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	buf := &bytes.Buffer{}
	require.NoError(t, jpeg.Encode(buf, newTestImage(200, 150), &jpeg.Options{Quality: 95}))
	jpegPath := filepath.Join(dir, "cover.jpg")
	require.NoError(t, os.WriteFile(jpegPath, buf.Bytes(), 0o600))

	loaded, err := lib.LoadImage(jpegPath)
	require.NoError(t, err)

	secret := []byte("jpeg carrier, png output")
	stego := hideStego(t, loaded, "jpeg seed", secret)

	out := filepath.Join(dir, "secret.png")
	require.NoError(t, lib.SaveImage(stego, out))

	// The output must be a real PNG, not a re-encoded JPEG: JPEG's lossy
	// compression would destroy the hidden bits.
	outBytes, err := os.ReadFile(out)
	require.NoError(t, err)
	_, err = png.Decode(bytes.NewReader(outBytes))
	require.NoError(t, err)

	reloaded, err := lib.LoadImage(out)
	require.NoError(t, err)
	got, err := revealSecret(t, reloaded, "jpeg seed")
	require.NoError(t, err)
	require.Equal(t, secret, got)
}
