// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package icon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"coregui/internal/golden"
)

// big is slow to draw under the race detector, so the tests share it.
var big = Draw(256, Green)

func nrgba(img *image.RGBA) *image.NRGBA {
	out := image.NewNRGBA(img.Bounds())
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}

func TestDrawGolden(t *testing.T) {
	for name, c := range map[string]color.RGBA{"green": Green, "gray": Gray, "red": Red} {
		golden.Check(t, name+"-48", nrgba(Draw(48, c)))
	}
	golden.Check(t, "green-16", nrgba(Draw(16, Green)))
}

func TestICO(t *testing.T) {
	small := Draw(16, Green)
	b := ICO(small, big)
	le := binary.LittleEndian
	if le.Uint16(b[2:]) != 1 || le.Uint16(b[4:]) != 2 {
		t.Fatalf("bad ICONDIR % x", b[:6])
	}
	for i, want := range []struct {
		size byte
		data []byte
	}{{16, ImageData(small)}, {0, PNG(big)}} { // 0 means 256
		e := b[6+16*i:]
		n, off := le.Uint32(e[8:]), le.Uint32(e[12:])
		if e[0] != want.size || !bytes.Equal(b[off:off+n], want.data) {
			t.Errorf("entry %d does not match its image", i)
		}
	}
}

func TestImageData(t *testing.T) {
	d := ImageData(Draw(20, Green))
	le := binary.LittleEndian
	// 40-byte header, 32-bit pixels, 1-bit mask padded to 4 bytes per row, double height.
	if le.Uint32(d) != 40 || le.Uint32(d[4:]) != 20 || le.Uint32(d[8:]) != 40 || len(d) != 40+20*20*4+4*20 {
		t.Errorf("bad DIB: header % x, %d bytes", d[:16], len(d))
	}
	if _, err := png.Decode(bytes.NewReader(ImageData(big))); err != nil {
		t.Errorf("256px image must be a PNG: %v", err)
	}
}

func TestGroupIcon(t *testing.T) {
	img := Draw(32, Green)
	d := ImageData(img)
	b := GroupIcon([]*image.RGBA{img}, [][]byte{d}, 7)
	le := binary.LittleEndian
	if len(b) != 6+14 || b[6] != 32 || int(le.Uint32(b[14:])) != len(d) || le.Uint16(b[18:]) != 7 {
		t.Errorf("bad GRPICONDIR % x", b)
	}
}
