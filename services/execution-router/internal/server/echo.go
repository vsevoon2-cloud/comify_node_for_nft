package server

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"image/png"
)

// echoPNG returns a deterministic 128x128 RGBA PNG derived from the prompt hash.
func echoPNG(prompt string) []byte {
	h := sha256.Sum256([]byte(prompt))
	c := color.RGBA{R: h[0], G: h[1], B: h[2], A: 255}
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
