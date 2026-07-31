//go:build ignore

// gen_cover.go writes a small, noisy test carrier PNG to testdata/cover.png so
// the spike harness has a deterministic input. Run with: go run gen_cover.go
package main

import (
	"image"
	"image/png"
	"math/rand/v2"
	"os"
)

func main() {
	const w, h = 320, 240
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewChaCha8([32]byte{'s', 'p', 'i', 'k', 'e'}))
	for y := range h {
		for x := range w {
			o := img.PixOffset(x, y)
			jitter := func(c int) byte {
				v := c + int(r.IntN(17)) - 8
				return byte(min(255, max(0, v)))
			}
			img.Pix[o] = jitter(x * 255 / w)
			img.Pix[o+1] = jitter(y * 255 / h)
			img.Pix[o+2] = jitter((x + y) * 255 / (w + h))
			img.Pix[o+3] = 255
		}
	}

	f, err := os.Create("testdata/cover.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}
