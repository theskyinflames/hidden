package lib_test

import (
	"image"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/lib"
)

// newBlankImage returns an all-zero NRGBA image; its LSBs carry no header
// magic, so it stands in for an image not produced by this tool.
func newBlankImage(w, h int) *image.NRGBA {
	return image.NewNRGBA(image.Rect(0, 0, w, h))
}

func TestHeaderMarshalParseRoundTrip(t *testing.T) {
	t.Parallel()

	want := lib.Header{
		Version: lib.FormatVersion,
		KDF:     lib.KDFArgon2id,
		Params:  lib.KDFParams{Time: 7, Memory: 256 * 1024, Threads: 8, KeyLen: 32},
	}

	data, err := want.MarshalBinary()
	require.NoError(t, err)
	require.Len(t, data, lib.HeaderSize)

	got, err := lib.ParseHeader(data)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestParseHeaderRejectsWrongMagic(t *testing.T) {
	t.Parallel()

	data := make([]byte, lib.HeaderSize) // all zero: no magic
	_, err := lib.ParseHeader(data)
	require.ErrorIs(t, err, lib.ErrUnknownFormat)
}

func TestParseHeaderRejectsShortInput(t *testing.T) {
	t.Parallel()

	_, err := lib.ParseHeader([]byte{1, 2, 3})
	require.ErrorIs(t, err, lib.ErrUnknownFormat)
}

func TestParseHeaderRejectsUnknownVersion(t *testing.T) {
	t.Parallel()

	h := lib.DefaultHeader()
	h.Version = lib.FormatVersion + 1
	data, err := h.MarshalBinary()
	require.NoError(t, err)

	_, err = lib.ParseHeader(data)
	require.ErrorIs(t, err, lib.ErrUnsupportedVersion)
}

// TestRevealUsesStoredKDFParams proves reveal derives keys from the params
// recorded in the image, not from the current defaults: an image whose header
// carries non-default (but valid) params still round-trips, because both hide
// and reveal read those same stored params.
func TestRevealUsesStoredKDFParams(t *testing.T) {
	t.Parallel()

	img := newTestImage(200, 150)
	salt, err := lib.GenerateSalt()
	require.NoError(t, err)

	header := lib.DefaultHeader()
	header.Params = fastKDFParams()
	header.Params.Time = 2 // distinct from both the default (3) and fastKDFParams (1)

	encKey, permKey, err := lib.DeriveKeys([]byte("stored-params seed"), salt, header.Params)
	require.NoError(t, err)
	aad, err := lib.AssociatedData(header, salt)
	require.NoError(t, err)
	nonce, ciphertext, err := lib.Encrypt(encKey, []byte("recovered via stored params"), aad)
	require.NoError(t, err)
	require.NoError(t, lib.Embed(img, header, salt, permKey, nonce, ciphertext))

	gotHeader, gotSalt, err := lib.ExtractHeaderAndSalt(img)
	require.NoError(t, err)
	require.Equal(t, uint32(2), gotHeader.Params.Time)

	gotEncKey, gotPermKey, err := lib.DeriveKeys([]byte("stored-params seed"), gotSalt, gotHeader.Params)
	require.NoError(t, err)
	gotNonce, gotCiphertext, err := lib.ExtractPayload(img, gotPermKey)
	require.NoError(t, err)
	gotAAD, err := lib.AssociatedData(gotHeader, gotSalt)
	require.NoError(t, err)
	plaintext, err := lib.Decrypt(gotEncKey, gotNonce, gotCiphertext, gotAAD)
	require.NoError(t, err)
	require.Equal(t, []byte("recovered via stored params"), plaintext)
}

// TestExtractHeaderRejectsNonToolImage confirms a plain image with no embedded
// header is reported as an unknown format rather than misread.
func TestExtractHeaderRejectsNonToolImage(t *testing.T) {
	t.Parallel()

	// A uniform (all-zero LSB) image has no header magic in its low bits.
	_, _, err := lib.ExtractHeaderAndSalt(newBlankImage(200, 150))
	require.ErrorIs(t, err, lib.ErrUnknownFormat)
}
