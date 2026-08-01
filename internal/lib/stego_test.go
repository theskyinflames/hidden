package lib_test

import (
	"bytes"
	"image"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/lib"
)

// newUniformImage returns an NRGBA image whose R/G/B channels are all v (alpha
// opaque). A flat mid-value carrier makes the direction of LSB changes easy to
// observe.
func newUniformImage(w, h int, v byte) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i+3 < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = v, v, v, 255
	}
	return img
}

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

// TestEmbedUsesLSBMatchingNotReplacement is a steganalysis smoke check. On a
// flat 128 carrier (low bit 0), LSB *replacement* of a 1-bit would always yield
// 129 and never 127 — the pairs-of-values artifact chi-square/RS detectors key
// on. LSB *matching* nudges ±1, so both 127 and 129 appear. Seeing 127 proves
// the down direction runs, i.e. we are not doing replacement.
func TestEmbedUsesLSBMatchingNotReplacement(t *testing.T) {
	t.Parallel()

	img := newUniformImage(96, 96, 128)
	_, permKey, salt := testKeys(t, "steganalysis seed")
	nonce := make([]byte, 24)
	ciphertext := bytes.Repeat([]byte{0xA5}, 512) // many 1-bits to embed

	require.NoError(t, lib.Embed(img, lib.DefaultHeader(), salt, permKey, nonce, ciphertext))

	var saw127, saw129 bool
	for i := 0; i+3 < len(img.Pix); i += 4 {
		for c := range 3 { // R, G, B only; alpha is never touched
			switch img.Pix[i+c] {
			case 127:
				saw127 = true
			case 129:
				saw129 = true
			}
		}
	}
	require.True(t, saw129, "expected some channels nudged up to 129")
	require.True(t, saw127, "LSB matching should nudge some channels down to 127; replacement never would")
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

// TestMaxSecretBytesIsTheExactBoundary drives the real Encrypt→Embed path (the
// one MaxSecretBytes claims to predict): a secret of exactly MaxSecretBytes must
// fit, and one byte more must overflow to ErrCapacity — proving the reported max
// accounts for padding and the AEAD tag, not just raw pixel capacity.
func TestMaxSecretBytesIsTheExactBoundary(t *testing.T) {
	t.Parallel()

	img := newTestImage(48, 48)
	encKey, permKey, salt := testKeys(t, "capacity seed")
	max := lib.MaxSecretBytes(img)
	require.Positive(t, max)

	embed := func(secretLen int) error {
		fresh := newTestImage(48, 48) // Embed mutates in place; start clean each time
		nonce, ciphertext, err := lib.Encrypt(encKey, bytes.Repeat([]byte{'x'}, secretLen), nil)
		require.NoError(t, err)
		return lib.Embed(fresh, lib.DefaultHeader(), salt, permKey, nonce, ciphertext)
	}

	require.NoError(t, embed(max), "a secret of MaxSecretBytes should fit")
	require.ErrorIs(t, embed(max+1), lib.ErrCapacity, "one byte over the max should not fit")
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
