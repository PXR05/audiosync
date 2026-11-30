package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

func CircleIconPNG(size int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	center := float64(size-1) / 2.0
	radius := float64(size) * 0.42

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dist := math.Hypot(float64(x)-center, float64(y)-center)
			alpha := clamp01(radius + 0.5 - dist)
			if alpha > 0 {
				img.SetNRGBA(x, y, color.NRGBA{
					R: 255,
					G: 255,
					B: 255,
					A: uint8(math.Round(alpha * 255)),
				})
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TrayIconPNG() []byte {
	return CircleIconPNG(32)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
