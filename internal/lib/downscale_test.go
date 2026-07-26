package lib_test

import (
	"image"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/lib"
)

func TestDownscaleFitsWithinMaxAndKeepsAspect(t *testing.T) {
	t.Parallel()

	got := lib.Downscale(newTestImage(400, 200), 100)
	require.Equal(t, image.Rect(0, 0, 100, 50), got.Bounds(), "landscape scales by the wider side, aspect preserved")

	got = lib.Downscale(newTestImage(200, 400), 100)
	require.Equal(t, image.Rect(0, 0, 50, 100), got.Bounds(), "portrait scales by the taller side")
}

func TestDownscaleNeverUpscalesOrRunsWhenDisabled(t *testing.T) {
	t.Parallel()

	small := newTestImage(50, 50)
	require.Same(t, small, lib.Downscale(small, 100), "already within bound: returned unchanged")
	require.Same(t, small, lib.Downscale(small, 0), "maxDim 0 disables downscaling")
	require.Same(t, small, lib.Downscale(small, -5), "non-positive maxDim disables downscaling")
}

func TestDownscaleAveragesSourcePixels(t *testing.T) {
	t.Parallel()

	// A 2x2 image collapsed to 1x1 must yield the mean of the four pixels.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i, v := range []byte{0, 80, 160, 240} { // one value per pixel
		o := i * 4
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = v, v, v, 255
	}

	got := lib.Downscale(img, 1)
	require.Equal(t, image.Rect(0, 0, 1, 1), got.Bounds())
	require.Equal(t, []byte{120, 120, 120, 255}, got.Pix, "mean of 0,80,160,240 is 120")
}
