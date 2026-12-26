// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package canvas

import (
	"image"
	"testing"

	"coregui/internal/golden"
)

func newCanvas(w, h int) *Canvas {
	return &Canvas{Pix: make([]byte, w*h*4), W: w, H: h, Stride: w * 4}
}

func toImage(c *Canvas) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	for i := 0; i < len(c.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.Pix[i+2], c.Pix[i+1], c.Pix[i], 255
	}
	return img
}

func TestShapesGolden(t *testing.T) {
	c := newCanvas(96, 64)
	c.Fill(Hex(0x121417))
	c.Border(4, 4, 60, 40, 9, 1.5, Hex(0x272c35), Hex(0x1a1e25))
	c.RoundRect(10.5, 10.25, 40.75, 30, 6, Hex(0x2ed573))
	c.Circle(76, 24, 12, Hex(0xff5c5c))
	c.RoundRect(-10, 50, 200, 58, 0, Hex(0xe8eaed)) // clipped by the canvas
	golden.Check(t, "shapes", toImage(c))
}

// Shapes outside the canvas must not write anywhere, not even past the buffer.
func TestClipping(t *testing.T) {
	c := newCanvas(8, 8)
	c.RoundRect(-50, -50, -10, -10, 4, Hex(0xffffff))
	c.Circle(100, 100, 20, Hex(0xffffff))
	for i, v := range c.Pix {
		if v != 0 {
			t.Fatalf("byte %d was written", i)
		}
	}
}

func TestHex(t *testing.T) {
	if got := Hex(0x2ed573); got != (Color{0x2e, 0xd5, 0x73}) {
		t.Errorf("Hex = %v", got)
	}
}
