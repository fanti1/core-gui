// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
)

// osAffinity asks the kernel in another way than the code under test.
func osAffinity(t *testing.T, pid int) cpu.Mask {
	t.Helper()
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "Cpus_allowed_list:"); ok {
			m, err := cpu.ParseList(v)
			if err != nil {
				t.Fatal(err)
			}
			return m
		}
	}
	t.Fatal("no Cpus_allowed_list")
	return 0
}

func TestParseStat(t *testing.T) {
	fields := " S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 4242 20 21"
	if start, err := parseStat("77 (cs2) x) 1 (" + ")" + fields); err != nil || start != 4242 {
		t.Errorf("%d, %v", start, err)
	}
	if _, err := parseStat("77 (cs2)" + strings.Replace(fields, "S", "Z", 1)); !errors.Is(err, enforcer.ErrGone) {
		t.Errorf("zombie: %v", err)
	}
	for _, s := range []string{"", "77 (cs2", "77 (cs2) S 1"} {
		if _, err := parseStat(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestAutostartFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := system{}
	if got := s.Autostart(); got != autostart.Off {
		t.Fatalf("no file: %v", got)
	}
	if err := s.SetAutostart(true); err != nil || s.Autostart() != autostart.On {
		t.Fatalf("on: %v, %v", s.Autostart(), err)
	}
	f, _ := desktopFile()
	if err := os.WriteFile(f, []byte(autostart.DesktopEntry("/old/coregui")), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := s.Autostart(); got != autostart.Moved {
		t.Errorf("moved: %v", got)
	}
	if err := s.SetAutostart(false); err != nil || s.Autostart() != autostart.Off {
		t.Errorf("off: %v, %v", s.Autostart(), err)
	}
}
