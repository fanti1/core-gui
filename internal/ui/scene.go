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

// Kind is the form of a shape.
type Kind int

const (
	Fill   Kind = iota // rounded rectangle
	Border             // rounded rectangle with an outline
	Ring               // only the outline
	Slash              // line from the bottom left to the top right corner
)

type Shape struct {
	Rect
	Kind         Kind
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

// Role tells assistive technology what a control is.
type Role int

const (
	Button Role = iota
	Radio       // one of the "Remove from CS2" options
	Switch
)

// Control is something the user can click or reach with the keyboard, in Tab order.
type Control struct {
	Rect
	ID       ID
	Role     Role
	Name     string // read aloud by screen readers
	On       bool   // selected (Radio) or turned on (Switch)
	Disabled bool
}

// Scene is a fully laid out page: shapes first, then the icon and the texts on top.
type Scene struct {
	W, H     int
	Theme    *Theme
	Shapes   []Shape
	Texts    []Text
	Controls []Control
	Icon     Rect
	Summary  string // the content that is not a control, for screen readers

	scale float64 // pixels per DIP
	view  View
}

// At returns the control under a pixel (None if there is none).
func (s *Scene) At(x, y int) ID {
	for _, c := range s.Controls {
		if !c.Disabled && c.Contains(x, y) {
			return c.ID
		}
	}
	return None
}

// Control returns the control with an ID, or nil.
func (s *Scene) Control(id ID) *Control {
	for i := range s.Controls {
		if s.Controls[i].ID == id {
			return &s.Controls[i]
		}
	}
	return nil
}

// Draw paints the background and the shapes.
func (s *Scene) Draw(c *canvas.Canvas) {
	c.Fill(s.Theme.Bg)
	for _, h := range s.Shapes {
		switch h.Kind {
		case Fill:
			c.RoundRect(h.X0, h.Y0, h.X1, h.Y1, h.Radius, h.Fill)
		case Border:
			c.Border(h.X0, h.Y0, h.X1, h.Y1, h.Radius, h.Line, h.Border, h.Fill)
		case Ring:
			c.Ring(h.X0, h.Y0, h.X1, h.Y1, h.Radius, h.Line, h.Border)
		case Slash:
			c.Line(h.X0, h.Y1, h.X1, h.Y0, h.Line, h.Border)
		}
	}
}

// px converts a DIP rectangle to pixels, rounded like GDI needs it.
func (s *Scene) px(x, y, w, h float64) Rect {
	r := func(v float64) float64 { return float64(int(v*s.scale + 0.5)) }
	return Rect{r(x), r(y), r(x + w), r(y + h)}
}

func (s *Scene) add(k Kind, x0, y0, x1, y1, r, line float64, border, fill canvas.Color) {
	n := s.scale
	s.Shapes = append(s.Shapes, Shape{Rect{x0 * n, y0 * n, x1 * n, y1 * n}, k, r * n, line * n, fill, border})
}

func (s *Scene) fill(x0, y0, x1, y1, r float64, c canvas.Color) {
	s.add(Fill, x0, y0, x1, y1, r, 0, c, c)
}

func (s *Scene) border(x0, y0, x1, y1, r float64, border, fill canvas.Color) {
	s.add(Border, x0, y0, x1, y1, r, 1, border, fill)
}

func (s *Scene) circle(cx, cy, r float64, c canvas.Color) { s.fill(cx-r, cy-r, cx+r, cy+r, r, c) }

func (s *Scene) text(t string, x, y, w, h float64, f Font, c canvas.Color, a Align) {
	s.Texts = append(s.Texts, Text{s.px(x, y, w, h), t, f, c, a})
}

// control registers a control and draws the focus ring if it has the keyboard focus.
func (s *Scene) control(x, y, w, h, radius float64, c Control) {
	c.Rect = s.px(x, y, w, h)
	s.Controls = append(s.Controls, c)
	if s.view.Focus == c.ID {
		s.add(Ring, x-3, y-3, x+w+3, y+h+3, radius+3, 2, s.Theme.Focus, s.Theme.Focus)
	}
}
