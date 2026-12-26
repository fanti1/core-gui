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

// ID identifies a control.
type ID int

const (
	None ID = iota
	Pause
	Retry
	CopyDiagnostics
	OptionCPU0
	OptionCore0
	OptionCore01
	Autostart
	CloseToTray
	Language
	About
	Link
	KeepLog
	Back
)

// OptionIDs maps the controls of "Remove from CS2" to modes.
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

// View is what only the window knows.
type View struct {
	Page   Page
	Hover  ID // under the mouse
	Focus  ID // with the keyboard focus, None if it should not be visible
	Copied bool
	DPI    int
	Theme  *Theme
}

const (
	Width        = 380 // client width of the window in DIP
	left, right  = 16, Width - 16
	noticeHeight = 46 + 14
	aboutHeight  = 540
)

// Height is the client height of the window in DIP. It changes with the notice.
func (s *State) Height() float64 {
	if s.Notice == nil {
		return s.MaxHeight() - noticeHeight
	}
	return s.MaxHeight()
}

// MaxHeight is the height with a notice.
func (s *State) MaxHeight() float64 {
	main := 68 + s.statusCardHeight() + 14 + 22 + 46 + 16 + 22 + 132 + 14 + 18 + 14
	return max(main, aboutHeight) + noticeHeight
}

func (s *State) statusCardHeight() float64 {
	return 80 + float64(len(cpuRows(s.Status.Topology)))*rowHeight + 24 + 44
}

// Layout places everything on a page. It is a pure function of its arguments.
func Layout(st *State, v View) *Scene {
	s := &Scene{Theme: v.Theme, scale: float64(v.DPI) / 96, view: v}
	size := s.px(0, 0, Width, st.Height())
	s.W, s.H = int(size.X1), int(size.Y1)

	s.Icon = s.px(18, 17, 34, 34)
	s.text(AppName, 62, 13, 302, 26, FontTitle, s.Theme.Text, Left)
	s.text(st.Lang.T("tagline"), 62, 38, 302, 18, FontBody, s.Theme.Muted, Left)
	if v.Page == AboutPage {
		s.about(st)
	} else {
		s.main(st)
	}
	return s
}

func (s *Scene) main(st *State) {
	l, th, v := st.Lang, s.Theme, s.view

	y := 68.0
	s.statusCard(st, y)
	y += st.statusCardHeight() + 14

	// What to remove. Each option says which CPUs it removes on this machine.
	s.text(strings.ToUpper(l.T("remove_group")), 18, y, 344, 16, FontSection, th.Muted, Left)
	y += 22
	s.border(left, y, right, y+46, 9, th.Outline, th.Inset)
	opts := st.Status.Topology.Options()
	ow := (right - left) / float64(max(len(opts), 1))
	for i, opt := range opts {
		id, x := optionID(opt.Mode), left+float64(i)*ow
		fg, sub := th.Text, th.Muted
		switch {
		case st.Selected(opt):
			s.fill(x+4, y+4, x+ow-4, y+42, 6, th.Accent)
			fg, sub = th.OnAccent, th.OnAccent
		case !opt.Enabled:
			fg, sub = th.Disabled, th.Disabled
		case v.Hover == id:
			s.fill(x+4, y+4, x+ow-4, y+42, 6, th.Hover)
		}
		s.text(st.ModeName(opt.Mode), x+5, y+5, ow-10, 20, FontBold, fg, Center)
		s.text(st.OptionDetail(opt), x+5, y+23, ow-10, 17, FontSmall, sub, Center)
		s.control(x+4, y+4, ow-8, 38, 6, Control{
			ID: id, Role: Radio, Name: st.OptionName(opt), On: st.Selected(opt), Disabled: !opt.Enabled,
		})
	}
	y += 46 + 16

	// Options: two switches and the language picker.
	s.text(strings.ToUpper(l.T("options")), 18, y, 344, 16, FontSection, th.Muted, Left)
	y += 22
	s.border(left, y, right, y+132, 10, th.Separator, th.Card)
	s.switchRow(y, Autostart, l.T("autostart"), st.AutostartHint(), st.Autostart == autostart.On)
	s.fill(28, y+44, 352, y+45, 0, th.Separator)
	s.switchRow(y+44, CloseToTray, l.T("close_tray"), "", st.Settings.CloseToTray)
	s.fill(28, y+88, 352, y+89, 0, th.Separator)
	s.row(y+88, Language)
	s.text(l.T("language"), 30, y+88, 100, 44, FontBody, th.Text, Left)
	s.text(st.LanguageLabel()+"  ▾", 130, y+88, 220, 44, FontBody, th.Muted, Right)
	s.control(left+2, y+90, right-left-4, 40, 8, Control{ID: Language, Name: l.T("language") + ": " + st.LanguageLabel()})

	s.footer(st)
}

func (s *Scene) statusCard(st *State, y float64) {
	l, th := st.Lang, s.Theme
	h := st.statusCardHeight()
	s.border(left, y, right, y+h, 10, th.Separator, th.Card)

	dot := th.Bad
	switch st.Status.State {
	case enforcer.Idle, enforcer.Applying:
		dot = th.Neutral
	case enforcer.Verified:
		dot = th.Good
	case enforcer.Paused, enforcer.Conflict:
		dot = th.Warn
	}
	title, detail := st.StatusLines()
	s.circle(33, y+24, 5, dot)
	s.text(title, 46, y+13, 306, 22, FontBold, th.Text, Left)
	s.text(detail, 28, y+38, 326, 38, FontBody, th.Muted, Wrap)

	s.cpuGrid(st, y+80)
	ly := y + h - 24 - 44
	s.fill(30, ly+3, 42, ly+15, 3, th.Used)
	s.text(l.T("legend_used"), 48, ly-1, 138, 20, FontSmall, th.Muted, Left)
	s.removed(190, ly+3, 202, ly+15)
	s.text(l.T("legend_removed"), 208, ly-1, 142, 20, FontSmall, th.Muted, Left)

	// The action that helps in the current state.
	by := y + h - 42
	pause := Control{ID: Pause, Name: st.PauseLabel()}
	switch {
	case st.Status.State == enforcer.Unsupported: // nothing to pause
		s.button(28, by, 324, 32, s.copyControl(st))
	case st.CanRetry():
		s.button(28, by, 158, 32, Control{ID: Retry, Name: l.T("retry")})
		s.button(194, by, 158, 32, pause)
	default:
		s.button(28, by, 324, 32, pause)
	}

	s.Summary = title + ". " + detail
	if all := st.Status.Topology.All(); all != 0 {
		s.Summary += " " + l.T("legend_removed") + ": CPU " + st.Status.Excluded.String() + "."
	}
	if n := st.NoticeText(); n != "" {
		s.Summary += " " + n
	}
}

const (
	rowHeight  = 26
	rowCells   = 16
	threadGap  = 1.5 // between threads of the same core
	coreGap    = 6   // between cores that have several threads
	singlesGap = 4   // between cores when none has several threads
)

// cpuRows splits the cores into rows of at most rowCells threads. A core never spans
// two rows.
func cpuRows(t cpu.Topology) (rows [][]cpu.Mask) {
	n := 0
	for _, c := range t.Cores {
		if len(rows) == 0 || n+c.Count() > rowCells {
			rows, n = append(rows, nil), 0
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], c)
		n += c.Count()
	}
	return rows
}

// cpuGrid draws one cell per logical CPU, with the threads of a core close together.
func (s *Scene) cpuGrid(st *State, y float64) {
	th, status := s.Theme, st.Status
	rows := cpuRows(status.Topology)
	gap := float64(singlesGap)
	for _, c := range status.Topology.Cores {
		if c.Count() > 1 {
			gap = coreGap
		}
	}
	cw := 320.0
	for _, row := range rows { // the fullest row decides the width of a cell
		cells, free := 0, 320-gap*float64(len(row)-1)
		for _, c := range row {
			cells += c.Count()
			free -= threadGap * float64(c.Count()-1)
		}
		cw = min(cw, free/float64(cells))
	}
	for i, row := range rows {
		x, cy := 30.0, y+float64(i)*rowHeight
		for _, core := range row {
			for _, n := range core.List() {
				fill, fg := th.Planned, th.UsedText
				switch {
				case status.State == enforcer.Verified && status.Actual.Has(n):
					fill = th.Used
				case status.State >= enforcer.Paused:
					fill, fg = th.Other, th.Text
				}
				if status.Excluded.Has(n) && status.State != enforcer.Paused {
					s.removed(x, cy, x+cw, cy+22)
					fg = th.Bad
				} else {
					s.fill(x, cy, x+cw, cy+22, 4, fill)
				}
				s.text(strconv.Itoa(n), x, cy, cw, 22, FontCell, fg, Center)
				x += cw + threadGap
			}
			x += gap - threadGap
		}
	}
}

// removed marks a CPU taken away from CS2 with a shape too, not only with a color: an
// empty box with a slash, while the used ones are filled.
func (s *Scene) removed(x0, y0, x1, y1 float64) {
	c := s.Theme.Bad
	s.add(Slash, x0+1.5, y0+1.5, x1-1.5, y1-1.5, 0, 1, mix(s.Theme.Card, c, 0.45), c)
	s.add(Ring, x0, y0, x1, y1, 4, 1.2, c, c)
}

// mix returns a color between a (0) and b (1).
func mix(a, b canvas.Color, t float64) canvas.Color {
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + 0.5) }
	return canvas.Color{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B)}
}

func (s *Scene) button(x, y, w, h float64, c Control) {
	fill := s.Theme.Inset
	if s.view.Hover == c.ID {
		fill = s.Theme.Hover
	}
	s.border(x, y, x+w, y+h, 8, s.Theme.Outline, fill)
	s.text(c.Name, x+6, y, w-12, h, FontBody, s.Theme.Text, Center)
	s.control(x, y, w, h, 8, c)
}

func (s *Scene) copyControl(st *State) Control {
	c := Control{ID: CopyDiagnostics, Name: st.Lang.T("copy_diag")}
	if s.view.Copied {
		c.Name = st.Lang.T("copied")
	}
	return c
}

// row draws the hover background of a 44 DIP row in a card.
func (s *Scene) row(y float64, id ID) {
	if s.view.Hover == id {
		s.fill(left+1, y+1, right-1, y+43, 9, s.Theme.Hover)
	}
}

// switchRow draws a labeled switch, with a hint below the label if there is a problem.
func (s *Scene) switchRow(y float64, id ID, label, hint string, on bool) {
	th := s.Theme
	s.row(y, id)
	name := label
	if hint == "" {
		s.text(label, 30, y, 272, 44, FontBody, th.Text, Left)
	} else {
		s.text(label, 30, y+5, 272, 18, FontBody, th.Text, Left)
		s.text(hint, 30, y+23, 272, 16, FontSmall, th.Bad, Left)
		name += ". " + hint
	}
	x, ty := right-16-42.0, y+11
	track, knob, knobX := th.TrackOff, th.KnobOff, x+11
	if on {
		track, knob, knobX = th.Accent, th.OnAccent, x+31
	}
	s.fill(x, ty, x+42, ty+22, 11, track)
	s.circle(knobX, ty+11, 7.5, knob)
	s.control(left+2, y+2, right-left-4, 40, 8, Control{ID: id, Role: Switch, Name: name, On: on})
}

// footer has the notice, the link to the About page and the version.
func (s *Scene) footer(st *State) {
	th := s.Theme
	y := st.Height() - 14 - 18
	if st.Notice != nil {
		ny := y - noticeHeight
		s.border(left, ny, right, ny+46, 9, th.Bad, th.Card)
		s.text(st.NoticeText(), 28, ny+4, 324, 38, FontBody, th.Text, Wrap)
	}
	c := th.Muted
	if s.view.Hover == About {
		c = th.Link
	}
	s.text(st.Lang.T("about"), 18, y, 120, 18, FontBody, c, Left)
	s.control(left, y-3, 124, 24, 5, Control{ID: About, Name: st.Lang.T("about")})
	s.text("v"+st.Version+" · "+Credit, 170, y, 194, 18, FontSmall, th.Muted, Right)
}

func (s *Scene) about(st *State) {
	l, th := st.Lang, s.Theme
	bottom := st.Height() - 70
	y := 68.0
	s.border(left, y, right, bottom, 10, th.Separator, th.Card)
	s.text(l.T("about"), 32, y+14, 316, 22, FontBold, th.Text, Left)
	s.text(l.T("about_text"), 32, y+42, 316, 122, FontBody, th.Muted, Wrap)
	y += 176
	lines := []string{l.Tf("version", st.Version), l.T("license"), l.Tf("created_by", Credit)}
	for _, line := range lines {
		s.text(line, 32, y, 316, 20, FontBody, th.Text, Left)
		y += 21
	}
	link := th.Link
	if s.view.Hover == Link {
		link = th.Text
	}
	s.text("github.com/"+Credit, 32, y, 160, 20, FontBody, link, Left)
	s.control(28, y-1, 164, 22, 4, Control{ID: Link, Name: "github.com/" + Credit})

	s.fill(28, bottom-98, 352, bottom-97, 0, th.Separator)
	s.switchRow(bottom-96, KeepLog, l.T("keep_log"), "", st.Settings.Log)
	s.button(28, bottom-44, 324, 32, s.copyControl(st))

	by := st.Height() - 56
	s.button(left, by, right-left, 38, Control{ID: Back, Name: l.T("back")})
	s.Summary = l.T("about_text") + " " + strings.Join(lines, ". ")
}
