package lib

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // register JPEG decoder
	"image/png"
	"io"
	"os"
)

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

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return normalize(src), nil
}

// DecodeImage decodes a PNG or JPEG from raw bytes, e.g. one just produced
// by Embed and held in memory.
func DecodeImage(data []byte) (*image.NRGBA, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return normalize(src), nil
}

// SaveImage writes img as a PNG file. PNG is the only supported output
// format because it's lossless: saving as JPEG would destroy the
// least-significant bits Embed relies on to hide data.
func SaveImage(img *image.NRGBA, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create image: %w", err)
	}
	defer func() { _ = f.Close() }()

	if err := EncodeImage(img, f); err != nil {
		return err
	}
	return f.Close()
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
