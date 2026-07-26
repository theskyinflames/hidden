package app_test

import (
	"context"
	"image"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/app"
	"github.com/theskyinflames/hidden/internal/lib"
)

// fastParams keeps Argon2 light so the use-case tests stay quick; production
// defaults are exercised in the lib package.
func fastParams() lib.KDFParams {
	return lib.KDFParams{Time: 1, Memory: 8 * 1024, Threads: 1, KeyLen: 32}
}

// newTestImage returns a deterministic, non-uniform NRGBA carrier.
func newTestImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i+3 < len(img.Pix); i += 4 {
		img.Pix[i] = byte(i * 7)
		img.Pix[i+1] = byte(i * 13)
		img.Pix[i+2] = byte(i * 3)
		img.Pix[i+3] = 255
	}
	return img
}

func TestHideRevealRoundTrip(t *testing.T) {
	t.Parallel()

	secret := []byte("abandon ability able about above absent absorb abstract absurd abuse")
	res, err := app.HideHandler{}.Handle(context.Background(), app.HideCommand{
		Carrier: newTestImage(200, 150),
		Secret:  secret,
		Seed:    []byte("correct horse battery staple"),
		Params:  fastParams(),
	})
	require.NoError(t, err)
	require.NotNil(t, res.Stego)
	require.Positive(t, res.DeriveDuration)

	rev, err := app.RevealHandler{}.Handle(context.Background(), app.RevealQuery{
		Stego: res.Stego,
		Seed:  []byte("correct horse battery staple"),
	})
	require.NoError(t, err)
	require.Equal(t, secret, rev.Plaintext)
}

func TestRevealWrongSeedFails(t *testing.T) {
	t.Parallel()

	res, err := app.HideHandler{}.Handle(context.Background(), app.HideCommand{
		Carrier: newTestImage(200, 150),
		Secret:  []byte("do not share your seed phrase"),
		Seed:    []byte("right seed"),
		Params:  fastParams(),
	})
	require.NoError(t, err)

	_, err = app.RevealHandler{}.Handle(context.Background(), app.RevealQuery{
		Stego: res.Stego,
		Seed:  []byte("wrong seed"),
	})
	require.ErrorIs(t, err, lib.ErrWrongSeed)
}

func TestHideCarrierTooSmall(t *testing.T) {
	t.Parallel()

	_, err := app.HideHandler{}.Handle(context.Background(), app.HideCommand{
		Carrier: newTestImage(4, 4), // far too small to hold header+salt+payload
		Secret:  []byte("too big for this tiny carrier"),
		Seed:    []byte("seed"),
		Params:  fastParams(),
	})
	require.ErrorIs(t, err, lib.ErrCapacity)
}

func TestRevealRejectsNonToolImage(t *testing.T) {
	t.Parallel()

	// A blank image carries no header magic in its low bits.
	_, err := app.RevealHandler{}.Handle(context.Background(), app.RevealQuery{
		Stego: image.NewNRGBA(image.Rect(0, 0, 200, 150)),
		Seed:  []byte("seed"),
	})
	require.ErrorIs(t, err, lib.ErrUnknownFormat)
}

func TestCommandAndQueryNames(t *testing.T) {
	t.Parallel()

	require.Equal(t, "hide", app.HideCommand{}.CommandName())
	require.Equal(t, "reveal", app.RevealQuery{}.QueryName())
}
