package lib_test

import (
	"image"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/lib"
)

// newTestImage returns a deterministic, non-uniform NRGBA image so LSB
// embedding exercises varied pixel values rather than an all-zero canvas.
func newTestImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			off := img.PixOffset(x, y)
			img.Pix[off] = byte((x * 7) % 256)
			img.Pix[off+1] = byte((y * 13) % 256)
			img.Pix[off+2] = byte((x + y) % 256)
			img.Pix[off+3] = 255
		}
	}
	return img
}

// fastKDFParams returns deliberately light Argon2id parameters so tests that
// need real key derivation stay fast. The production defaults
// (DefaultKDFParams) are far stronger and are exercised on their own by
// TestDefaultKDFParamsAreValid.
func fastKDFParams() lib.KDFParams {
	return lib.KDFParams{Time: 1, Memory: 8 * 1024, Threads: 1, KeyLen: 32}
}

func testKeys(t *testing.T, seed string) (encKey, permKey, salt []byte) {
	t.Helper()
	salt, err := lib.GenerateSalt()
	require.NoError(t, err)
	encKey, permKey, err = lib.DeriveKeys([]byte(seed), salt, fastKDFParams())
	require.NoError(t, err)
	return encKey, permKey, salt
}

func TestEmbedExtractRoundTrip(t *testing.T) {
	t.Parallel()

	img := newTestImage(64, 64)
	_, permKey, salt := testKeys(t, "seed phrase")
	nonce := make([]byte, 24)
	for i := range nonce {
		nonce[i] = byte(i)
	}
	ciphertext := []byte("this stands in for an encrypted payload of arbitrary bytes")

	require.NoError(t, lib.Embed(img, lib.DefaultHeader(), salt, permKey, nonce, ciphertext))

	gotHeader, gotSalt, err := lib.ExtractHeaderAndSalt(img)
	require.NoError(t, err)
	require.Equal(t, lib.DefaultHeader(), gotHeader)
	require.Equal(t, salt, gotSalt)

	gotNonce, gotCiphertext, err := lib.ExtractPayload(img, permKey)
	require.NoError(t, err)
	require.Equal(t, nonce, gotNonce)
	require.Equal(t, ciphertext, gotCiphertext)
}

func TestEmbedCapacityExceededReturnsError(t *testing.T) {
	t.Parallel()

	img := newTestImage(4, 4) // far too small: 48 slots total
	_, permKey, salt := testKeys(t, "seed phrase")
	nonce := make([]byte, 24)
	ciphertext := []byte("way too big for this tiny image")

	err := lib.Embed(img, lib.DefaultHeader(), salt, permKey, nonce, ciphertext)
	require.ErrorIs(t, err, lib.ErrCapacity)
}

func TestCapacityGrowsWithImageSize(t *testing.T) {
	t.Parallel()

	small := lib.Capacity(newTestImage(16, 16))
	large := lib.Capacity(newTestImage(128, 128))
	require.Greater(t, large, small)
}

func TestEmbedDifferentPermKeysScatterDifferently(t *testing.T) {
	t.Parallel()

	base := newTestImage(64, 64)
	imgA := newTestImage(64, 64)
	imgB := newTestImage(64, 64)
	salt, err := lib.GenerateSalt()
	require.NoError(t, err)
	_, permKeyA, err := lib.DeriveKeys([]byte("seed A"), salt, fastKDFParams())
	require.NoError(t, err)
	_, permKeyB, err := lib.DeriveKeys([]byte("seed B"), salt, fastKDFParams())
	require.NoError(t, err)

	nonce := make([]byte, 24)
	ciphertext := []byte("identical payload, different seeds")

	require.NoError(t, lib.Embed(imgA, lib.DefaultHeader(), salt, permKeyA, nonce, ciphertext))
	require.NoError(t, lib.Embed(imgB, lib.DefaultHeader(), salt, permKeyB, nonce, ciphertext))

	require.NotEqual(t, imgA.Pix, imgB.Pix)
	require.NotEqual(t, base.Pix, imgA.Pix)
}
