// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"

	"coregui/internal/autostart"
	"coregui/internal/config"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
)

// smt has 2 threads per core, numbered like Windows does.
func smt(cores int) cpu.Topology {
	var c []cpu.Mask
	var all cpu.Mask
	for i := range cores {
		c = append(c, 0b11<<(2*i))
		all |= 0b11 << (2 * i)
	}
	return cpu.NewTopology(all, c)
}

func newState(lang string, topo cpu.Topology, mode cpu.Mode, st enforcer.State) *State {
	s := &State{Settings: config.Default(), Lang: i18n.Find(lang), Version: "1.2.3"}
	s.Settings.Mode = mode
	s.Status = enforcer.Status{State: st, Mode: mode, Topology: topo, Excluded: topo.Excluded(mode)}
	s.Status.Target, _ = cpu.Target(topo.All(), s.Status.Excluded)
	switch st {
	case enforcer.Verified:
		s.Status.PIDs, s.Status.Actual = []int{1234}, s.Status.Target
	case enforcer.Failed:
		s.Status.PIDs, s.Status.Err = []int{1234}, enforcer.ErrRejected
	case enforcer.NoPermission:
		s.Status.PIDs, s.Status.Err = []int{1234}, fs.ErrPermission
	}
	return s
}

func TestStatusLines(t *testing.T) {
	cases := []struct {
		st            enforcer.State
		title, detail string
	}{
		{enforcer.Idle, "Waiting for CS2", "CS2 will use CPU 2-15 (of 0-15)."},
		{enforcer.Applying, "Applying...", "Moving CS2 to CPU 2-15."},
		{enforcer.Verified, "CS2 without Core 0", "Verified: CS2 uses CPU 2-15 (PID 1234)."},
		{enforcer.Failed, "Could not change CS2", "Error: the system did not accept the change"},
	}
	for _, c := range cases {
		title, detail := newState("en", smt(8), cpu.Core0, c.st).StatusLines()
		if title != c.title || detail != c.detail {
			t.Errorf("%v: %q / %q", c.st, title, detail)
		}
	}
	if _, detail := newState("en", smt(1), cpu.Core0, enforcer.Idle).StatusLines(); !strings.Contains(detail, "no CPU") {
		t.Errorf("impossible option: %q", detail)
	}
}

// A3: after a click, texts describe the mode of the result, not the new setting.
func TestStatusNeverMixesModes(t *testing.T) {
	s := newState("en", smt(8), cpu.Core0, enforcer.Verified)
	s.Settings.Mode = cpu.Core01
	if title, detail := s.StatusLines(); title != "CS2 without Core 0" || !strings.Contains(detail, "2-15") {
		t.Errorf("%q / %q", title, detail)
	}
}

// Every state must have its own title and explanation in every language.
func TestEveryStateIsExplained(t *testing.T) {
	for _, l := range i18n.All {
		seen := map[string]bool{}
		for st := range enforcer.NumStates {
			title, detail := newState(l.Code, smt(8), cpu.Core0, st).StatusLines()
			if title == "" || detail == "" || seen[title] || strings.Contains(title+detail, "%!") {
				t.Errorf("%s, state %d: %q / %q", l.Code, st, title, detail)
			}
			seen[title] = true
		}
	}
}

func TestOptions(t *testing.T) {
	s := newState("en", smt(8), cpu.Core0, enforcer.Idle)
	var got []string
	for _, o := range s.Status.Topology.Options() {
		mark := ""
		if s.Selected(o) {
			mark = "*"
		}
		got = append(got, mark+s.OptionName(o))
	}
	if want := "CPU 0 (one thread only)|*Core 0 (CPU 0-1)|Core 0 and 1 (CPU 0-3)"; strings.Join(got, "|") != want {
		t.Errorf("%q", got)
	}
	// Without SMT "CPU 0" is hidden, but a saved cpu0 still shows as selected.
	s = newState("en", cpu.NewTopology(0xFF, nil), cpu.CPU0, enforcer.Idle)
	if o := s.Status.Topology.Options(); len(o) != 2 || !s.Selected(o[0]) || s.Selected(o[1]) {
		t.Errorf("%+v", o)
	}
}

func TestCauseHidesPaths(t *testing.T) {
	secret := `C:\Users\someone\config`
	for _, err := range []error{
		&fs.PathError{Op: "open", Path: secret, Err: syscall.EACCES},
		&os.LinkError{Op: "rename", Old: secret, New: secret, Err: errors.New("denied")},
		&fs.PathError{Op: "open", Path: secret, Err: errors.New("bad")},
		os.NewSyscallError("x", errors.New("y")),
	} {
		if got := Cause(err).Error(); strings.Contains(got, "someone") || got == "" {
			t.Errorf("%T: %q", err, got)
		}
	}
	s := newState("en", smt(8), cpu.Core0, enforcer.Idle)
	if s.NoticeText() != "" {
		t.Error("no notice expected")
	}
	s.Notice = &Notice{"save_failed", &fs.PathError{Op: "open", Path: secret, Err: errors.New("disk full")}}
	if got := s.NoticeText(); got != "Could not save the settings: disk full" {
		t.Errorf("%q", got)
	}
}

func TestLabels(t *testing.T) {
	s := newState("de", smt(8), cpu.Core0, enforcer.Verified)
	if s.LanguageLabel() != "Automatisch (Deutsch)" || s.Tooltip() != "CoreGUI — CS2 ohne Core 0" {
		t.Errorf("%q, %q", s.LanguageLabel(), s.Tooltip())
	}
	s.Settings.Lang = "de"
	if s.LanguageLabel() != "Deutsch" || s.AutostartHint() != "" {
		t.Errorf("%q, %q", s.LanguageLabel(), s.AutostartHint())
	}
	s.Autostart = autostart.Moved
	moved := s.AutostartHint()
	s.Autostart = autostart.Disabled
	if moved == "" || s.AutostartHint() == "" || moved == s.AutostartHint() {
		t.Error("each autostart problem needs its own hint")
	}
}

// Every area must be inside the window and clickable at its center.
func TestLayoutAreas(t *testing.T) {
	for _, dpi := range []int{96, 144, 192} {
		for _, page := range []Page{Main, AboutPage} {
			s := newState("en", smt(8), cpu.Core0, enforcer.Verified)
			s.Notice = &Notice{"save_failed", errors.New("x")}
			sc := Layout(s, page, None, dpi)
			if len(sc.Areas) == 0 {
				t.Fatal("no areas")
			}
			for _, a := range sc.Areas {
				if a.X0 < 0 || a.Y0 < 0 || a.X1 > float64(sc.W) || a.Y1 > float64(sc.H) {
					t.Errorf("dpi %d page %d: area %d outside the window", dpi, page, a.ID)
				}
				if got := sc.At(int(a.X0+a.X1)/2, int(a.Y0+a.Y1)/2); got != a.ID {
					t.Errorf("dpi %d page %d: center of area %d hits %d", dpi, page, a.ID, got)
				}
			}
		}
	}
}

// An option that would leave no CPU cannot be clicked.
func TestDisabledOption(t *testing.T) {
	for _, a := range Layout(newState("en", smt(2), cpu.Core0, enforcer.Idle), Main, None, 96).Areas {
		if a.ID == OptionCore01 {
			t.Error("Core 0 and 1 on a 2-core machine must be disabled")
		}
	}
}
