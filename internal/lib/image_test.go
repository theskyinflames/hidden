package lib_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/lib"
)

// pngHeaderWithDimensions builds just enough of a valid PNG — the 8-byte
// signature plus a well-formed IHDR chunk declaring width×height — for
// image.DecodeConfig to report those dimensions. No IDAT is included, so
// nothing forces a pixel-buffer allocation: the point is to prove the size
// bound rejects the image from the header alone.
func pngHeaderWithDimensions(t *testing.T, width, height uint32) []byte {
	t.Helper()

	var ihdr bytes.Buffer
	require.NoError(t, binary.Write(&ihdr, binary.BigEndian, width))
	require.NoError(t, binary.Write(&ihdr, binary.BigEndian, height))
	ihdr.Write([]byte{8, 6, 0, 0, 0}) // bit depth 8, colour type 6 (RGBA), default compression/filter/interlace

	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) // PNG signature

	require.NoError(t, binary.Write(&buf, binary.BigEndian, uint32(ihdr.Len())))
	chunk := append([]byte("IHDR"), ihdr.Bytes()...)
	buf.Write(chunk)
	require.NoError(t, binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(chunk)))

	return buf.Bytes()
}

func TestDecodeImageRejectsOversizedCarrier(t *testing.T) {
	t.Parallel()

	// 100k × 100k = 10^10 pixels, far above MaxPixels. Rejected from the
	// header, so this never allocates a ~40 GB pixel buffer.
	data := pngHeaderWithDimensions(t, 100_000, 100_000)

	_, err := lib.DecodeImage(data)
	require.ErrorIs(t, err, lib.ErrImageTooLarge)
}

func TestDecodeImageAcceptsInBoundsCarrier(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, newTestImage(64, 64)))

	img, err := lib.DecodeImage(buf.Bytes())
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, 64, 64), img.Bounds())
}
