// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package golden compares images with PNG files stored in testdata.
// Run the tests with UPDATE_GOLDEN=1 to rewrite them after an intended change.
package golden

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Tolerance is the largest accepted difference per color channel: enough for
// floating-point differences between CPUs, not for a visible change.
const Tolerance = 3

// Check fails the test if img differs from testdata/<name>.png by more than Tolerance.
func Check(t *testing.T, name string, img *image.NRGBA) {
	t.Helper()
	file := filepath.Join("testdata", name+".png")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := write(file, img); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if want.Bounds() != img.Bounds() {
		t.Fatalf("%s: size %v, want %v", name, img.Bounds(), want.Bounds())
	}
	bad, worst := 0, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if d := diff(img, want, x, y); d > Tolerance {
				bad, worst = bad+1, max(worst, d)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%s: %d pixels differ (worst by %d)", name, bad, worst)
	}
}

func diff(a, b image.Image, x, y int) int {
	r1, g1, b1, a1 := a.At(x, y).RGBA()
	r2, g2, b2, a2 := b.At(x, y).RGBA()
	worst := 0
	for _, p := range [][2]uint32{{r1, r2}, {g1, g2}, {b1, b2}, {a1, a2}} {
		worst = max(worst, max(int(p[0]>>8)-int(p[1]>>8), int(p[1]>>8)-int(p[0]>>8)))
	}
	return worst
}

func write(file string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
