package lib_test

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/lib"
)

// hide is the same sequence cmd/hidden's "hide" subcommand runs.
func hide(t *testing.T, img *image.NRGBA, seed string, secret []byte) *image.NRGBA {
	t.Helper()
	salt, err := lib.GenerateSalt()
	require.NoError(t, err)
	header := lib.DefaultHeader()
	header.Params = fastKDFParams() // keep the round-trip fast; params are stored in the header regardless
	encKey, permKey, err := lib.DeriveKeys([]byte(seed), salt, header.Params)
	require.NoError(t, err)
	aad, err := lib.AssociatedData(header, salt)
	require.NoError(t, err)
	nonce, ciphertext, err := lib.Encrypt(encKey, secret, aad)
	require.NoError(t, err)
	require.NoError(t, lib.Embed(img, header, salt, permKey, nonce, ciphertext))
	return img
}

// reveal is the same sequence cmd/hidden's "reveal" subcommand runs.
func reveal(seed string, img *image.NRGBA) ([]byte, error) {
	header, salt, err := lib.ExtractHeaderAndSalt(img)
	if err != nil {
		return nil, err
	}
	encKey, permKey, err := lib.DeriveKeys([]byte(seed), salt, header.Params)
	if err != nil {
		return nil, err
	}
	nonce, ciphertext, err := lib.ExtractPayload(img, permKey)
	if err != nil {
		return nil, err
	}
	aad, err := lib.AssociatedData(header, salt)
	if err != nil {
		return nil, err
	}
	return lib.Decrypt(encKey, nonce, ciphertext, aad)
}

func TestRealCryptoHideRevealRoundTrip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	carrier := newTestImage(200, 150)
	require.NoError(t, lib.SaveImage(carrier, filepath.Join(dir, "cover.png")))

	loaded, err := lib.LoadImage(filepath.Join(dir, "cover.png"))
	require.NoError(t, err)

	secret := []byte("abandon ability able about above absent absorb abstract absurd abuse access accident")
	stego := hide(t, loaded, "correct horse battery staple", secret)

	out := filepath.Join(dir, "secret.png")
	require.NoError(t, lib.SaveImage(stego, out))

	reloaded, err := lib.LoadImage(out)
	require.NoError(t, err)

	got, err := reveal("correct horse battery staple", reloaded)
	require.NoError(t, err)
	require.Equal(t, secret, got)
}

func TestHideRevealFromJPEGCarrier(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := newTestImage(200, 150)
	buf := &bytes.Buffer{}
	require.NoError(t, jpeg.Encode(buf, src, &jpeg.Options{Quality: 95}))
	jpegPath := filepath.Join(dir, "cover.jpg")
	require.NoError(t, os.WriteFile(jpegPath, buf.Bytes(), 0o600))

	loaded, err := lib.LoadImage(jpegPath)
	require.NoError(t, err)

	secret := []byte("jpeg carrier, png output")
	stego := hide(t, loaded, "jpeg seed", secret)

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
	got, err := reveal("jpeg seed", reloaded)
	require.NoError(t, err)
	require.Equal(t, secret, got)
}

func TestRevealWithWrongSeedFails(t *testing.T) {
	t.Parallel()

	img := newTestImage(200, 150)
	secret := []byte("do not share your seed phrase")
	stego := hide(t, img, "right seed", secret)

	_, err := reveal("wrong seed", stego)
	require.ErrorIs(t, err, lib.ErrWrongSeed)
}
