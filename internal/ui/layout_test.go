// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

import (
	"errors"
	"math"
	"strings"
	"testing"

	"coregui/internal/canvas"
	"coregui/internal/config"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
)

func hybrid() cpu.Topology { // 8 cores with 2 threads, 16 with one
	var c []cpu.Mask
	for i := range 8 {
		c = append(c, 0b11<<(2*i))
	}
	return cpu.NewTopology(1<<32-1, c)
}

var topologies = map[string]cpu.Topology{
	"unknown": {}, "1": cpu.NewTopology(1, nil), "2": smt(1), "4": cpu.NewTopology(0xF, nil), "8": smt(4),
	"16": smt(8), "32 hybrid": hybrid(), "64": smt(32), "64 cores": cpu.NewTopology(1<<64-1, nil),
}

// Everything must be inside the window, and controls must not overlap, for every
// machine, state, page and scale.
func TestLayoutGeometry(t *testing.T) {
	for name, topo := range topologies {
		for st := range enforcer.NumStates {
			for _, page := range []Page{Main, AboutPage} {
				for _, notice := range []*Notice{nil, {"save_failed", errors.New("x")}} {
					for _, dpi := range []int{72, 96, 120, 144, 192} {
						s := newState("en", topo, cpu.Core0, st)
						s.Notice = notice
						sc := Layout(s, View{Page: page, DPI: dpi, Theme: &Dark})
						checkGeometry(t, name, sc)
					}
				}
			}
		}
	}
}

func checkGeometry(t *testing.T, name string, sc *Scene) {
	t.Helper()
	inside := func(what string, r Rect) {
		t.Helper()
		if r.X0 < 0 || r.Y0 < 0 || r.X1 > float64(sc.W)+1 || r.Y1 > float64(sc.H)+1 || r.X1 <= r.X0 || r.Y1 <= r.Y0 ||
			math.IsNaN(r.X0+r.X1) {
			t.Fatalf("%s: %s %v outside %dx%d", name, what, r, sc.W, sc.H)
		}
	}
	for _, h := range sc.Shapes {
		inside("shape", h.Rect)
	}
	for _, x := range sc.Texts {
		inside("text "+x.S, x.Rect)
	}
	seen := map[ID]bool{}
	for i, c := range sc.Controls {
		inside("control "+c.Name, c.Rect)
		if c.Name == "" || c.ID == None || seen[c.ID] {
			t.Fatalf("%s: control %+v needs a name and its own ID", name, c)
		}
		seen[c.ID] = true
		want := c.ID
		if c.Disabled {
			want = None
		}
		if got := sc.At(int(c.X0+c.X1)/2, int(c.Y0+c.Y1)/2); got != want {
			t.Fatalf("%s: the center of %q hits %d", name, c.Name, got)
		}
		for _, o := range sc.Controls[:i] {
			if c.X0 < o.X1 && o.X0 < c.X1 && c.Y0 < o.Y1 && o.Y0 < c.Y1 {
				t.Fatalf("%s: %q overlaps %q", name, c.Name, o.Name)
			}
		}
	}
	if len(sc.Controls) == 0 || sc.Summary == "" {
		t.Fatalf("%s: nothing for the keyboard or the screen reader", name)
	}
}

// Each CPU appears once, and threads of a core are closer than different cores.
func TestCPUGrid(t *testing.T) {
	for name, topo := range topologies {
		sc := Layout(newState("en", topo, cpu.Core0, enforcer.Verified), View{DPI: 96, Theme: &Dark})
		cells := map[string]Rect{}
		for _, x := range sc.Texts {
			if x.Font == FontCell {
				if _, dup := cells[x.S]; dup {
					t.Errorf("%s: CPU %s twice", name, x.S)
				}
				cells[x.S] = x.Rect
				if w := x.X1 - x.X0; w < 14 {
					t.Errorf("%s: cell of %v px cannot hold two digits", name, w)
				}
			}
		}
		if len(cells) != topo.All().Count() {
			t.Errorf("%s: %d cells", name, len(cells))
		}
	}
	sc := Layout(newState("en", smt(4), cpu.Core0, enforcer.Verified), View{DPI: 384, Theme: &Dark})
	x := map[string]Rect{}
	for _, c := range sc.Texts {
		if c.Font == FontCell {
			x[c.S] = c.Rect
		}
	}
	if same, other := x["1"].X0-x["0"].X1, x["2"].X0-x["1"].X1; same >= other {
		t.Errorf("threads are %v apart, cores %v", same, other)
	}
}

// Removed CPUs differ from the used ones by shape, so color blindness does not matter.
func TestRemovedCPUsHaveAShape(t *testing.T) {
	count := func(st enforcer.State, mode cpu.Mode) (rings int) {
		for _, h := range Layout(newState("en", smt(8), mode, st), View{DPI: 96, Theme: &Dark}).Shapes {
			if h.Kind == Slash {
				rings++
			}
		}
		return rings - 1 // the legend
	}
	if n := count(enforcer.Verified, cpu.CPU0); n != 1 {
		t.Errorf("CPU 0: %d marks", n)
	}
	if n := count(enforcer.Idle, cpu.Core01); n != 4 {
		t.Errorf("Core 0 and 1: %d marks", n)
	}
	if n := count(enforcer.Paused, cpu.Core01); n != 0 {
		t.Errorf("paused: %d marks, but nothing is removed", n)
	}
}

func controlIDs(sc *Scene) (ids []ID) {
	for _, c := range sc.Controls {
		ids = append(ids, c.ID)
	}
	return ids
}

// Each state offers the action that solves it.
func TestActions(t *testing.T) {
	want := map[enforcer.State][]ID{
		enforcer.Idle: {Pause}, enforcer.Applying: {Pause}, enforcer.Verified: {Pause}, enforcer.Paused: {Pause},
		enforcer.Conflict: {Retry, Pause}, enforcer.NoPermission: {Retry, Pause}, enforcer.Failed: {Retry, Pause},
		enforcer.Unsupported: {CopyDiagnostics},
	}
	for st := range enforcer.NumStates {
		topo := smt(8)
		if st == enforcer.Unsupported {
			topo = cpu.Topology{}
		}
		got := controlIDs(Layout(newState("en", topo, cpu.Core0, st), View{DPI: 96, Theme: &Dark}))
		for i, id := range want[st] {
			if got[i] != id {
				t.Errorf("%v: controls %v, want first %v", st, got, want[st])
			}
		}
	}
}

func TestKeyboard(t *testing.T) {
	sc := Layout(newState("en", smt(8), cpu.Core0, enforcer.Idle), View{DPI: 96, Theme: &Dark})
	order := []ID{Pause, OptionCore0, Autostart, CloseToTray, Language, About}
	at := None
	for _, want := range append(order, Pause) { // and around
		if at = sc.Tab(at, 1); at != want {
			t.Fatalf("Tab: %v, want %v", at, want)
		}
	}
	at = None
	for i := range order {
		if at = sc.Tab(at, -1); at != order[len(order)-1-i] {
			t.Fatalf("Shift+Tab: %v", at)
		}
	}
	// Tab leaves the group from any of its options.
	if to := sc.Tab(OptionCPU0, 1); to != Autostart {
		t.Errorf("Tab from an option: %v", to)
	}
	// Arrows select inside the group and wrap around; elsewhere they only move.
	for _, c := range []struct {
		from, to ID
		dir      int
		sel      bool
	}{{OptionCore0, OptionCore01, 1, true}, {OptionCore01, OptionCPU0, 1, true}, {OptionCPU0, OptionCore01, -1, true}, {Autostart, CloseToTray, 1, false}} {
		if to, sel := sc.Arrow(c.from, c.dir); to != c.to || sel != c.sel {
			t.Errorf("arrow from %v: %v, %v", c.from, to, sel)
		}
	}
	// Disabled options are skipped.
	sc = Layout(newState("en", smt(2), cpu.Core0, enforcer.Idle), View{DPI: 96, Theme: &Dark})
	if to, _ := sc.Arrow(OptionCore0, 1); to != OptionCPU0 {
		t.Errorf("went to a disabled option: %v", to)
	}
	if c := sc.Control(OptionCore01); c == nil || !c.Disabled || sc.Control(Back) != nil {
		t.Errorf("%+v", c)
	}
	if (&Scene{}).Tab(None, 1) != None {
		t.Error("an empty page has no focus")
	}
}

// The focus ring appears around the focused control only.
func TestFocusRing(t *testing.T) {
	st := newState("en", smt(8), cpu.Core0, enforcer.Idle)
	rings := func(id ID) (n int) {
		for _, h := range Layout(st, View{DPI: 96, Theme: &Dark, Focus: id}).Shapes {
			if h.Kind == Ring && h.Border == Dark.Focus {
				n++
			}
		}
		return n
	}
	if rings(None) != 0 {
		t.Error("a ring without focus")
	}
	for _, id := range controlIDs(Layout(st, View{DPI: 96, Theme: &Dark})) {
		if rings(id) != 1 {
			t.Errorf("control %v: no visible focus", id)
		}
	}
}

func TestSwitchesAndCopy(t *testing.T) {
	st := newState("en", smt(8), cpu.Core0, enforcer.Idle)
	st.Settings = config.Settings{CloseToTray: true}
	sc := Layout(st, View{DPI: 96, Theme: &Dark})
	if sc.Control(Autostart).On || !sc.Control(CloseToTray).On || sc.Control(CloseToTray).Role != Switch {
		t.Error("switches do not follow the settings")
	}
	about := Layout(st, View{Page: AboutPage, DPI: 96, Theme: &Dark, Copied: true})
	if about.Control(CopyDiagnostics).Name != "Copied" {
		t.Error("copying has no feedback")
	}
}

func luminance(c canvas.Color) float64 {
	f := func(v uint8) float64 {
		if x := float64(v) / 255; x > 0.04045 {
			return math.Pow((x+0.055)/1.055, 2.4)
		} else {
			return x / 12.92
		}
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

// contrast is the WCAG 2 contrast ratio.
func contrast(a, b canvas.Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func TestContrast(t *testing.T) {
	d := Dark
	for _, c := range []struct {
		name   string
		fg, bg canvas.Color
		min    float64
	}{
		{"title", d.Text, d.Bg, 4.5}, {"text on a card", d.Text, d.Card, 4.5}, {"text on a button", d.Text, d.Inset, 4.5},
		{"text under the mouse", d.Text, d.Hover, 4.5}, {"muted", d.Muted, d.Bg, 4.5}, {"muted on a card", d.Muted, d.Card, 4.5},
		{"muted on an option", d.Muted, d.Inset, 4.5}, {"muted under the mouse", d.Muted, d.Hover, 4.5},
		{"selected option", d.OnAccent, d.Accent, 4.5}, {"link", d.Link, d.Card, 4.5}, {"link on the window", d.Link, d.Bg, 4.5},
		{"hint", d.Bad, d.Card, 4.5}, {"hint under the mouse", d.Bad, d.Hover, 4.5}, {"used CPU", d.UsedText, d.Used, 4.5},
		{"planned CPU", d.UsedText, d.Planned, 4.5}, {"other CPU", d.Text, d.Other, 4.5}, {"removed CPU", d.Bad, d.Card, 4.5},
		{"removed CPU over its slash", d.Bad, mix(d.Card, d.Bad, 0.45), 2}, // the slash only crosses the digits
		{"switch off", d.TrackOff, d.Card, 3}, {"switch on", d.Accent, d.Card, 3}, {"knob off", d.KnobOff, d.TrackOff, 3},
		{"knob on", d.OnAccent, d.Accent, 3}, {"switch off under the mouse", d.TrackOff, d.Hover, 3},
		{"button outline", d.Outline, d.Card, 3}, {"option group outline", d.Outline, d.Bg, 3}, {"selected option shape", d.Accent, d.Inset, 3},
		{"focus on a card", d.Focus, d.Card, 3}, {"focus on the window", d.Focus, d.Bg, 3}, {"focus by the selected option", d.Focus, d.Inset, 3},
		{"idle dot", d.Neutral, d.Card, 3}, {"good dot", d.Good, d.Card, 3}, {"warning dot", d.Warn, d.Card, 3}, {"bad dot", d.Bad, d.Card, 3},
		{"removed against used", d.Bad, d.Used, 2.5},
	} {
		if got := contrast(c.fg, c.bg); got < c.min {
			t.Errorf("%s: %.2f:1, want %.1f:1", c.name, got, c.min)
		}
	}
}

func TestHighContrast(t *testing.T) {
	black, white, blue := canvas.Hex(0), canvas.Hex(0xffffff), canvas.Hex(0x1aebff)
	th := HighContrast(black, white, blue, black, canvas.Hex(0x3ff23f), canvas.Hex(0xffff00))
	allowed := map[canvas.Color]bool{black: true, white: true, blue: true, canvas.Hex(0x3ff23f): true, canvas.Hex(0xffff00): true}
	for _, page := range []Page{Main, AboutPage} {
		sc := Layout(newState("en", smt(8), cpu.Core0, enforcer.Verified), View{Page: page, DPI: 96, Theme: &th})
		for _, x := range sc.Texts {
			if !allowed[x.Color] {
				t.Errorf("%q uses a color that is not from the system: %v", x.S, x.Color)
			}
		}
		for _, h := range sc.Shapes {
			if h.Kind == Fill && !allowed[h.Fill] {
				t.Errorf("shape color %v is not from the system", h.Fill)
			}
		}
	}
}

func TestDiagnostics(t *testing.T) {
	s := newState("pt", smt(8), cpu.Core0, enforcer.Failed)
	s.Notice = &Notice{"save_failed", errors.New("disk full")}
	s.Events = []string{"event one"}
	got := s.Diagnostics("TestOS 1")
	for _, want := range []string{
		"CoreGUI 1.2.3\nSystem: TestOS 1\n", "CPUs: 0-15 (16 logical, 8 physical cores)", "Cores: 0-1 | 2-3 | 4-5",
		"Mode: core0, removes CPU 0-1, target CPU 2-15", "State: failed (mode core0), 1 CS2 processes",
		"Last error: rejected; save_failed: disk full", "Autostart: off, close to tray: true, language: auto (pt)", "  event one\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestSummaryIsTranslated(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range i18n.All {
		sc := Layout(newState(l.Code, smt(8), cpu.Core0, enforcer.Verified), View{DPI: 96, Theme: &Dark})
		if seen[sc.Summary] || !strings.Contains(sc.Summary, "2-15") || !strings.Contains(sc.Summary, "0-1") {
			t.Errorf("%s: %q", l.Code, sc.Summary)
		}
		seen[sc.Summary] = true
	}
}
