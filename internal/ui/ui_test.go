// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

import (
	"testing"

	"coregui/internal/config"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
)

func state() *State {
	return &State{Settings: config.Default(), System: 0xFFFF, Lang: i18n.Find("en"), Version: "1.2.3"}
}

func TestStatusLines(t *testing.T) {
	s := state()
	if main, detail := s.StatusLines(); main != "Waiting for CS2..." || detail != "CS2 will use: CPU 1-15 (of 0-15)" {
		t.Errorf("%q / %q", main, detail)
	}
	s.Settings.Exclude = cpu.ExcludeCore01
	s.Status = enforcer.Status{State: enforcer.OK, PIDs: []int{12, 34}, Mask: 0xFFFE}
	// Known problem A3: the text claims Core 1 was removed while the mask still has it.
	if main, detail := s.StatusLines(); main != "✔ CS2 without Core 0 and 1 (PID 12, 34)" || detail != "Verified: CS2 uses CPU 1-15" {
		t.Errorf("%q / %q", main, detail)
	}
	s.Status = enforcer.Status{State: enforcer.Error, PIDs: []int{12}, Err: enforcer.ErrRejected}
	if main, detail := s.StatusLines(); main != "✖ Failed on CS2 (PID 12)" || detail != "Error: the system rejected the affinity" {
		t.Errorf("%q / %q", main, detail)
	}
}

// Every area must be inside the window and clickable at its center.
func TestLayoutAreas(t *testing.T) {
	for _, dpi := range []int{96, 144, 192} {
		for _, page := range []Page{Main, AboutPage} {
			sc := Layout(state(), page, None, dpi)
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
