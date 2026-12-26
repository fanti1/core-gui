// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"os"
	"strings"
	"testing"
)

// Characterization of 1.0.0: these tests record what it does, right or wrong, so the
// refactoring can prove it changed nothing. Fixes update them on purpose.

func tempConfig(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if content != "" {
		if err := os.MkdirAll(strings.TrimSuffix(configFile(), "config"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(configFile(), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	tempConfig(t, "exclude=01\r\nclose_to_tray=0\nlang=de\nunknown=1\ngarbage\n")
	loadSettings()
	if exclude.Load() != excludeCore01 || closeToTray.Load() || languageSetting() != "de" {
		t.Fatalf("loaded %#x %v %q", exclude.Load(), closeToTray.Load(), languageSetting())
	}
	saveSettings()
	b, err := os.ReadFile(configFile())
	if err != nil || string(b) != "exclude=01\nclose_to_tray=0\nlang=de\n" {
		t.Errorf("saved %q, %v", b, err)
	}
}

func TestSettingsDefaults(t *testing.T) {
	tempConfig(t, "")
	loadSettings()
	if exclude.Load() != excludeCore0 || !closeToTray.Load() || languageSetting() != "auto" {
		t.Errorf("defaults %#x %v %q", exclude.Load(), closeToTray.Load(), languageSetting())
	}
}

func TestStatusLines(t *testing.T) {
	applyLanguage("en")
	exclude.Store(excludeCore01)
	main, detail := statusLines(status{state: stateOK, pids: []int{12, 34}, mask: 0xFFFE})
	// Known problem A3: the text claims Core 1 was removed while the mask still has it.
	if main != "✔ CS2 without Core 0 and 1 (PID 12, 34)" || detail != "Verified: CS2 uses CPU 1-15" {
		t.Errorf("%q / %q", main, detail)
	}
	main, detail = statusLines(status{state: stateError, pids: []int{12}, err: errRejected})
	if main != "✖ Failed on CS2 (PID 12)" || detail != "Error: the system rejected the affinity" {
		t.Errorf("%q / %q", main, detail)
	}
}

func TestParseCPUsTruncatesAt64(t *testing.T) {
	// Known problem A2: CPUs from 64 on silently disappear.
	if m, err := parseCPUs("0-127"); err != nil || m != 1<<64-1 {
		t.Errorf("%#x, %v", m, err)
	}
}

func TestDetectLanguage(t *testing.T) {
	if l := findLanguage("pt"); l == nil || l.name != "Português" {
		t.Error("pt not found")
	}
	if findLanguage("xx") != nil {
		t.Error("xx should not exist")
	}
	if findLanguage(detectLanguage()) == nil {
		t.Error("the detected language must exist")
	}
}
