// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

import (
	"strconv"
	"strings"

	"coregui/internal/canvas"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
)

// ID identifies a clickable area.
type ID int

const (
	None ID = iota
	Core0
	Core01
	Autostart
	CloseToTray
	Language
	About
	Back
	Link
)

type Page int

const (
	Main Page = iota
	AboutPage
)

// Dark palette.
var (
	cBg        = canvas.Hex(0x121417)
	cCard      = canvas.Hex(0x1a1e25)
	cBorder    = canvas.Hex(0x272c35)
	cHover     = canvas.Hex(0x232933)
	cText      = canvas.Hex(0xe8eaed)
	cMuted     = canvas.Hex(0x939aa5)
	cAccent    = canvas.Hex(0x2ed573)
	cAccentDim = canvas.Hex(0x1c4430)
	cPlanned   = canvas.Hex(0x1b2d24)
	cRed       = canvas.Hex(0xff5c5c)
	cRedDim    = canvas.Hex(0x41212a)
	cIdle      = canvas.Hex(0x6b7280)
	cTrackOff  = canvas.Hex(0x3a404a)
	cKnob      = canvas.Hex(0xf1f3f5)
	cSegBg     = canvas.Hex(0x14171c)
	cOnAccent  = canvas.Hex(0x0b0d10)
)

// Background is the window color before the first paint.
var Background = cBg

// Width is the client width of the window in DIP.
const Width = 380

const gridCols = 16

func statusCardHeight(sys cpu.Mask) float64 {
	rows := (len(sys.List()) + gridCols - 1) / gridCols
	return 64 + float64(rows)*26 + 24
}

// Height is the client height of the window in DIP.
func Height(sys cpu.Mask) float64 {
	return 68 + statusCardHeight(sys) + 14 + 58 + 16 + 22 + 132 + 14 + 18 + 14
}

// Layout places everything on a page. hover is the area under the mouse.
func Layout(st *State, page Page, hover ID, dpi int) *Scene {
	s := &Scene{Background: cBg, scale: float64(dpi) / 96}
	size := s.px(0, 0, Width, Height(st.System))
	s.W, s.H = int(size.X1), int(size.Y1)

	s.Icon = s.px(18, 17, 34, 34)
	s.text(AppName, 62, 13, 300, 26, FontTitle, cText, Left)
	s.text(st.Lang.T("tagline"), 62, 38, 300, 18, FontBody, cMuted, Left)
	if page == AboutPage {
		s.about(st, hover)
	} else {
		s.main(st, hover)
	}
	return s
}

func (s *Scene) main(st *State, hover ID) {
	ex, l := st.Settings.Exclude, st.Lang

	// Status card: state, detail line, CPU grid and legend.
	y := 68.0
	cardH := statusCardHeight(st.System)
	s.card(16, y, 364, y+cardH, 10, cBorder, cCard)
	dot := map[enforcer.State]canvas.Color{enforcer.Idle: cIdle, enforcer.OK: cAccent, enforcer.Error: cRed}[st.Status.State]
	s.circle(33, y+24, 5, dot)
	main, detail := st.StatusLines()
	main = strings.TrimLeft(main, "✔✖ ") // the colored dot already shows the state
	s.text(main, 46, y+13, 304, 22, FontBold, cText, Left)
	s.text(detail, 28, y+36, 322, 18, FontBody, cMuted, Left)

	cpus := st.System.List()
	cols := min(len(cpus), gridCols)
	const gap = 4.0
	cw := (320 - gap*float64(cols-1)) / float64(max(cols, 1))
	for k, n := range cpus {
		x := 30 + float64(k%gridCols)*(cw+gap)
		cy := y + 62 + float64(k/gridCols)*26
		fill, fg := cPlanned, cAccent // idle: planned use
		switch {
		case ex.Has(n):
			fill, fg = cRedDim, cRed
		case st.Status.State == enforcer.OK && st.Status.Mask.Has(n):
			fill, fg = cAccentDim, cAccent
		case st.Status.State == enforcer.Error:
			fill, fg = cHover, cMuted
		}
		s.shape(x, cy, x+cw, cy+22, 4, fill)
		s.text(strconv.Itoa(n), x, cy, cw, 22, FontCell, fg, Center)
	}
	ly := y + cardH - 26
	s.shape(30, ly+5, 40, ly+15, 2, cAccent)
	s.text(l.T("legend_used"), 46, ly, 140, 20, FontSmall, cMuted, Left)
	s.shape(190, ly+5, 200, ly+15, 2, cRed)
	s.text(l.T("legend_removed"), 206, ly, 140, 20, FontSmall, cMuted, Left)

	// Segmented control: Core 0 | Core 0 and 1.
	y += cardH + 14
	s.text(strings.ToUpper(l.T("remove_group")), 18, y, 330, 16, FontSection, cMuted, Left)
	y += 22
	s.card(16, y, 364, y+36, 9, cBorder, cSegBg)
	for i, opt := range []struct {
		id   ID
		mask cpu.Mask
		key  string
	}{{Core0, cpu.ExcludeCore0, "core0"}, {Core01, cpu.ExcludeCore01, "core01"}} {
		x0 := 16 + float64(i)*174
		fg := cText
		switch {
		case ex == opt.mask:
			s.shape(x0+4, y+4, x0+170, y+32, 6, cAccent)
			fg = cOnAccent
		case hover == opt.id:
			s.shape(x0+4, y+4, x0+170, y+32, 6, cHover)
		}
		s.text(l.T(opt.key), x0, y, 174, 36, FontBold, fg, Center)
		s.area(x0, y, 174, 36, opt.id)
	}

	// Options card: two toggles and the language picker.
	y += 36 + 16
	s.text(strings.ToUpper(l.T("options")), 18, y, 330, 16, FontSection, cMuted, Left)
	y += 22
	s.card(16, y, 364, y+132, 10, cBorder, cCard)
	rows := []struct {
		id    ID
		label string
	}{{Autostart, l.T("autostart")}, {CloseToTray, l.T("close_tray")}, {Language, l.T("language")}}
	for i, row := range rows {
		ry := y + float64(i)*44
		if hover == row.id {
			s.shape(17, ry+1, 363, ry+43, 9, cHover)
		}
		if i > 0 {
			s.shape(28, ry, 352, ry+1, 0, cBorder)
		}
		s.text(row.label, 30, ry, 220, 44, FontBody, cText, Left)
		s.area(16, ry, 348, 44, row.id)
	}
	s.toggle(y, st.Autostart)
	s.toggle(y+44, st.Settings.CloseToTray)
	s.text(st.languageLabel()+"  ▾", 150, y+88, 200, 44, FontBody, cMuted, Right)

	// Footer: About link and credit.
	y += 132 + 14
	aboutColor := cMuted
	if hover == About {
		aboutColor = cAccent
	}
	s.text(l.T("about"), 18, y, 150, 18, FontBody, aboutColor, Left)
	s.area(16, y-4, 120, 26, About)
	s.text("v"+st.Version+" · "+Credit, 170, y, 194, 18, FontSmall, cMuted, Right)
}

// toggle draws a switch at the right edge of the options row starting at rowY.
func (s *Scene) toggle(rowY float64, on bool) {
	x, y := 364-16-42.0, rowY+11
	track, knobX := cTrackOff, x+11
	if on {
		track, knobX = cAccent, x+31
	}
	s.shape(x, y, x+42, y+22, 11, track)
	s.circle(knobX, y+11, 8, cKnob)
}

func (s *Scene) about(st *State, hover ID) {
	l := st.Lang
	height := Height(st.System)
	y := 68.0
	s.card(16, y, 364, height-70, 10, cBorder, cCard)
	s.text(l.T("about"), 32, y+14, 300, 22, FontBold, cText, Left)
	s.text(l.T("about_text"), 32, y+42, 316, 110, FontBody, cMuted, Wrap)
	ly := y + 160
	for _, line := range []string{l.Tf("version", st.Version), l.T("license"), l.Tf("created_by", Credit)} {
		s.text(line, 32, ly, 316, 22, FontBody, cText, Left)
		ly += 24
	}
	link := cAccent
	if hover == Link {
		link = cKnob
	}
	s.text("github.com/"+Credit, 32, ly, 316, 22, FontBody, link, Left)
	s.area(30, ly, 160, 22, Link)

	by := height - 56
	fill := cCard
	if hover == Back {
		fill = cHover
	}
	s.card(16, by, 364, by+38, 9, cBorder, fill)
	s.text("← "+l.T("back"), 16, by, 348, 38, FontBold, cText, Center)
	s.area(16, by, 348, 38, Back)
}
