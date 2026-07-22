package lib

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // register JPEG decoder
	"image/png"
	"io"
	"os"
)

// MaxPixels bounds the total pixel count (width×height) of a carrier image.
// A crafted PNG/JPEG can declare enormous dimensions in its header; without a
// bound, decoding one allocates a pixel buffer sized to those dimensions and
// exhausts memory. 100 megapixels comfortably fits real photos (e.g. 48 MP
// phone shots) while rejecting adversarial inputs before any large allocation.
const MaxPixels = 100_000_000

// ErrImageTooLarge is returned when a carrier's declared dimensions exceed
// MaxPixels, or are non-positive.
var ErrImageTooLarge = errors.New("carrier image dimensions are out of bounds")

// LoadImage reads a PNG or JPEG file and returns it as an NRGBA bitmap
// normalized to origin (0,0), ready for pixel-level manipulation.
//
// The source format is irrelevant beyond this point: JPEG is lossy, so
// Embed's changes to the low bits of a JPEG-decoded image would only
// survive if the result is saved losslessly. SaveImage always writes PNG
// for exactly this reason.
func LoadImage(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	defer func() { _ = f.Close() }()

	return decodeBounded(f)
}

// DecodeImage decodes a PNG or JPEG from raw bytes, e.g. one just produced
// by Embed and held in memory.
func DecodeImage(data []byte) (*image.NRGBA, error) {
	return decodeBounded(bytes.NewReader(data))
}

// decodeBounded reads the image header first and rejects out-of-bounds
// dimensions before decoding the full pixel data, so an oversized declared
// resolution can't force a huge allocation. r is rewound between the header
// read and the full decode.
func decodeBounded(r io.ReadSeeker) (*image.NRGBA, error) {
	cfg, _, err := image.DecodeConfig(r)
	if err != nil {
		return nil, fmt.Errorf("decode image config: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, fmt.Errorf("%w: %dx%d (limit %d pixels)", ErrImageTooLarge, cfg.Width, cfg.Height, MaxPixels)
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("rewind image: %w", err)
	}

	src, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return normalize(src), nil
}

// SaveImage writes img as a PNG file, atomically: it encodes to a temp file in
// the same directory and renames it into place, so a failure mid-encode never
// truncates or destroys the file at path. PNG is the only supported output
// format because it's lossless: saving as JPEG would destroy the
// least-significant bits Embed relies on to hide data.
func SaveImage(img *image.NRGBA, path string) error {
	return atomicWrite(path, 0o644, func(w io.Writer) error {
		return EncodeImage(img, w)
	})
}

// EncodeImage writes img to w as PNG.
func EncodeImage(img *image.NRGBA, w io.Writer) error {
	if err := png.Encode(w, img); err != nil {
		return fmt.Errorf("encode png: %w", err)
	}
	return nil
}

// normalize copies src into a freshly allocated NRGBA image whose bounds
// start at (0,0) and whose stride is exactly Dx()*4, so slot-to-offset
// arithmetic elsewhere can assume a canonical layout.
func normalize(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}
