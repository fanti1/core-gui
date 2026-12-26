// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

import "coregui/internal/canvas"

// Rect is a rectangle in physical pixels.
type Rect struct{ X0, Y0, X1, Y1 float64 }

// Contains reports whether the pixel (x,y) is inside r.
func (r Rect) Contains(x, y int) bool {
	fx, fy := float64(x)+0.5, float64(y)+0.5
	return fx >= r.X0 && fx < r.X1 && fy >= r.Y0 && fy < r.Y1
}

// Shape is a filled rounded rectangle, with an outline when Line > 0.
type Shape struct {
	Rect
	Radius, Line float64
	Fill, Border canvas.Color
}

// Font identifies one of the few fonts of the window.
type Font int

const (
	FontTitle Font = iota
	FontBody
	FontBold
	FontSmall
	FontSection
	FontCell
	NumFonts
)

// Fonts has the size (in DIP) and weight of each font.
var Fonts = [NumFonts]struct {
	Size   float64
	Weight int
}{{20, 600}, {13, 400}, {13.5, 600}, {11.5, 400}, {11, 700}, {10.5, 600}}

type Align int

const (
	Left Align = iota
	Center
	Right
	Wrap // left-aligned, several lines, from the top
)

type Text struct {
	Rect
	S     string
	Font  Font
	Color canvas.Color
	Align Align
}

// Area is a clickable region.
type Area struct {
	Rect
	ID ID
}

// Scene is a fully laid out page: shapes first, then the icon and the texts on top.
type Scene struct {
	W, H       int
	Background canvas.Color
	Shapes     []Shape
	Texts      []Text
	Areas      []Area
	Icon       Rect

	scale float64 // pixels per DIP
}

// At returns the area under a pixel (None if there is none).
func (s *Scene) At(x, y int) ID {
	for _, a := range s.Areas {
		if a.Contains(x, y) {
			return a.ID
		}
	}
	return None
}

// Draw paints the background and the shapes.
func (s *Scene) Draw(c *canvas.Canvas) {
	c.Fill(s.Background)
	for _, h := range s.Shapes {
		if h.Line > 0 {
			c.Border(h.X0, h.Y0, h.X1, h.Y1, h.Radius, h.Line, h.Border, h.Fill)
		} else {
			c.RoundRect(h.X0, h.Y0, h.X1, h.Y1, h.Radius, h.Fill)
		}
	}
}

// px converts a DIP rectangle to pixels, rounded like GDI needs it.
func (s *Scene) px(x, y, w, h float64) Rect {
	r := func(v float64) float64 { return float64(int(v*s.scale + 0.5)) }
	return Rect{r(x), r(y), r(x + w), r(y + h)}
}

func (s *Scene) shape(x0, y0, x1, y1, r float64, c canvas.Color) {
	k := s.scale
	s.Shapes = append(s.Shapes, Shape{Rect: Rect{x0 * k, y0 * k, x1 * k, y1 * k}, Radius: r * k, Fill: c})
}

func (s *Scene) card(x0, y0, x1, y1, r float64, border, fill canvas.Color) {
	k := s.scale
	s.Shapes = append(s.Shapes, Shape{Rect: Rect{x0 * k, y0 * k, x1 * k, y1 * k}, Radius: r * k, Line: k, Fill: fill, Border: border})
}

func (s *Scene) circle(cx, cy, r float64, c canvas.Color) { s.shape(cx-r, cy-r, cx+r, cy+r, r, c) }

func (s *Scene) text(t string, x, y, w, h float64, f Font, c canvas.Color, a Align) {
	s.Texts = append(s.Texts, Text{s.px(x, y, w, h), t, f, c, a})
}

func (s *Scene) area(x, y, w, h float64, id ID) {
	s.Areas = append(s.Areas, Area{s.px(x, y, w, h), id})
}
