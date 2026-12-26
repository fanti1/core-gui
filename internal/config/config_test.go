// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package config

import (
	"testing"

	"coregui/internal/cpu"
)

func TestRoundTrip(t *testing.T) {
	s := Parse([]byte("exclude=01\r\nclose_to_tray=0\nlang=de\nunknown=1\ngarbage\n"))
	if s != (Settings{cpu.ExcludeCore01, false, "de"}) {
		t.Fatalf("parsed %+v", s)
	}
	if got := string(s.Format()); got != "exclude=01\nclose_to_tray=0\nlang=de\n" {
		t.Errorf("formatted %q", got)
	}
}

func TestDefaults(t *testing.T) {
	if s := Parse(nil); s != (Settings{cpu.ExcludeCore0, true, "auto"}) {
		t.Errorf("defaults %+v", s)
	}
}
