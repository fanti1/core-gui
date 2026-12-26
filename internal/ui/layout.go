// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

import (
	"strconv"
	"strings"

	"coregui/internal/autostart"
	"coregui/internal/canvas"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
)

// ID identifies a clickable area.
type ID int

const (
	None ID = iota
	OptionCPU0
	OptionCore0
	OptionCore01
	Pause
	Retry
	Autostart
	CloseToTray
	Language
	About
	Back
	Link
)

// OptionIDs maps the areas of the "Remove from CS2" control to modes.
var OptionIDs = map[ID]cpu.Mode{OptionCPU0: cpu.CPU0, OptionCore0: cpu.Core0, OptionCore01: cpu.Core01}

func optionID(m cpu.Mode) ID {
	for id, mode := range OptionIDs {
		if mode == m {
			return id
		}
	}
	return None
}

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
	cAmber     = canvas.Hex(0xf5b83d)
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

func (s *State) statusCardHeight() float64 {
	rows := (s.Status.Topology.All().Count() + gridCols - 1) / gridCols
	return 82 + float64(rows)*26 + 24 + 44
}

const noticeHeight = 46 + 14

// Height is the client height of the window in DIP. It changes with the notice.
func (s *State) Height() float64 {
	if s.Notice == nil {
		return s.MaxHeight() - noticeHeight
	}
	return s.MaxHeight()
}

// MaxHeight is the height with a notice.
func (s *State) MaxHeight() float64 {
	return 68 + s.statusCardHeight() + 14 + 22 + 46 + 16 + 22 + 132 + 14 + noticeHeight + 18 + 14
}

// Layout places everything on a page. hover is the area under the mouse.
func Layout(st *State, page Page, hover ID, dpi int) *Scene {
	s := &Scene{Background: cBg, scale: float64(dpi) / 96}
	size := s.px(0, 0, Width, st.Height())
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
	l := st.Lang
	bad := st.Status.State >= enforcer.NoPermission

	// Status card: state, detail line, CPU grid and legend.
	y := 68.0
	cardH := st.statusCardHeight()
	s.card(16, y, 364, y+cardH, 10, cBorder, cCard)
	dot := cIdle
	switch {
	case st.Status.State == enforcer.Verified:
		dot = cAccent
	case st.Status.State == enforcer.Paused || st.Status.State == enforcer.Conflict:
		dot = cAmber
	case bad:
		dot = cRed
	}
	s.circle(33, y+24, 5, dot)
	title, detail := st.StatusLines()
	s.text(title, 46, y+13, 304, 22, FontBold, cText, Left)
	s.text(detail, 28, y+36, 322, 36, FontBody, cMuted, Wrap)

	cpus := st.Status.Topology.All().List()
	cols := min(len(cpus), gridCols)
	const gap = 4.0
	cw := (320 - gap*float64(cols-1)) / float64(max(cols, 1))
	for k, n := range cpus {
		x := 30 + float64(k%gridCols)*(cw+gap)
		cy := y + 80 + float64(k/gridCols)*26
		fill, fg := cPlanned, cAccent // idle: planned use
		switch {
		case st.Status.State == enforcer.Paused:
			fill, fg = cHover, cMuted
		case st.Status.Excluded.Has(n):
			fill, fg = cRedDim, cRed
		case st.Status.State == enforcer.Verified && st.Status.Actual.Has(n):
			fill, fg = cAccentDim, cAccent
		case bad:
			fill, fg = cHover, cMuted
		}
		s.shape(x, cy, x+cw, cy+22, 4, fill)
		s.text(strconv.Itoa(n), x, cy, cw, 22, FontCell, fg, Center)
	}
	ly := y + cardH - 26 - 44
	s.shape(30, ly+5, 40, ly+15, 2, cAccent)
	s.text(l.T("legend_used"), 46, ly, 140, 20, FontSmall, cMuted, Left)
	s.shape(190, ly+5, 200, ly+15, 2, cRed)
	s.text(l.T("legend_removed"), 206, ly, 140, 20, FontSmall, cMuted, Left)

	if st.CanRetry() {
		s.button(28, y+cardH-42, 158, 32, st.PauseLabel(), Pause, hover)
		s.button(194, y+cardH-42, 158, 32, l.T("retry"), Retry, hover)
	} else {
		s.button(28, y+cardH-42, 324, 32, st.PauseLabel(), Pause, hover)
	}

	// Segmented control: what to remove. Each option says which CPUs it removes here.
	y += cardH + 14
	s.text(strings.ToUpper(l.T("remove_group")), 18, y, 330, 16, FontSection, cMuted, Left)
	y += 22
	s.card(16, y, 364, y+46, 9, cBorder, cSegBg)
	opts := st.Status.Topology.Options()
	ow := 348 / float64(max(len(opts), 1))
	for i, opt := range opts {
		id, x0 := optionID(opt.Mode), 16+float64(i)*ow
		fg, sub := cText, cMuted
		switch {
		case st.Selected(opt):
			s.shape(x0+4, y+4, x0+ow-4, y+42, 6, cAccent)
			fg, sub = cOnAccent, cOnAccent
		case !opt.Enabled:
			fg, sub = cIdle, cIdle
		case hover == id:
			s.shape(x0+4, y+4, x0+ow-4, y+42, 6, cHover)
		}
		s.text(st.ModeName(opt.Mode), x0+4, y+5, ow-8, 20, FontBold, fg, Center)
		s.text(st.OptionDetail(opt), x0+4, y+23, ow-8, 17, FontSmall, sub, Center)
		if opt.Enabled {
			s.area(x0, y, ow, 46, id)
		}
	}

	// Options card: two toggles and the language picker.
	y += 46 + 16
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
		if hint := st.AutostartHint(); row.id == Autostart && hint != "" {
			s.text(row.label, 30, ry+5, 270, 18, FontBody, cText, Left)
			s.text(hint, 30, ry+22, 270, 16, FontSmall, cRed, Left)
		} else {
			s.text(row.label, 30, ry, 270, 44, FontBody, cText, Left)
		}
		s.area(16, ry, 348, 44, row.id)
	}
	s.toggle(y, st.Autostart == autostart.On)
	s.toggle(y+44, st.Settings.CloseToTray)
	s.text(st.LanguageLabel()+"  ▾", 150, y+88, 200, 44, FontBody, cMuted, Right)

	y += 132 + 14
	if st.Notice != nil {
		s.card(16, y, 364, y+46, 9, cRed, cCard)
		s.text(st.NoticeText(), 28, y+5, 324, 36, FontBody, cText, Wrap)
		y += noticeHeight
	}

	// Footer: About link and credit.
	aboutColor := cMuted
	if hover == About {
		aboutColor = cAccent
	}
	s.text(l.T("about"), 18, y, 150, 18, FontBody, aboutColor, Left)
	s.area(16, y-4, 120, 26, About)
	s.text("v"+st.Version+" · "+Credit, 170, y, 194, 18, FontSmall, cMuted, Right)
}

func (s *Scene) button(x, y, w, h float64, label string, id, hover ID) {
	fill := cSegBg
	if hover == id {
		fill = cHover
	}
	s.card(x, y, x+w, y+h, 8, cBorder, fill)
	s.text(label, x+4, y, w-8, h, FontBody, cText, Center)
	s.area(x, y, w, h, id)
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
	height := st.Height()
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
