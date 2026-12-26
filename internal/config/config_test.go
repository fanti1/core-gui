// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package config

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"coregui/internal/cpu"
)

var (
	windows = cpu.NewTopology(0xFFFF, []cpu.Mask{0x3, 0xC, 0x30, 0xC0, 0x300, 0xC00, 0x3000, 0xC000})
	noSMT   = cpu.NewTopology(0xFF, nil)
	linux   = cpu.NewTopology(0xF, []cpu.Mask{0b0101, 0b1010}) // siblings 0/2 and 1/3
)

// Whoever updates from 1.0.0 keeps the CPUs that were removed.
func TestMigrate(t *testing.T) {
	cases := []struct {
		name, file string
		topo       cpu.Topology
		mode       cpu.Mode
		exact      bool
		removed    cpu.Mask
	}{
		{"Core 0", "exclude=0\nclose_to_tray=1\nlang=en\n", windows, cpu.CPU0, true, 0b1},
		{"Core 0 and 1 with siblings 0/1", "exclude=01\n", windows, cpu.Core0, true, 0b11},
		{"Core 0 and 1 without SMT", "exclude=01\n", noSMT, cpu.Core01, true, 0b11},
		{"Core 0 and 1 with siblings 0/2", "exclude=01\n", linux, cpu.Core01, false, 0b1111},
		{"unknown topology", "exclude=01\n", cpu.Topology{}, cpu.Core01, false, 0},
	}
	for _, c := range cases {
		s := Parse([]byte(c.file))
		if !s.Legacy() {
			t.Errorf("%s: not detected as a 1.0.0 file", c.name)
		}
		if exact := s.Migrate(c.topo); s.Mode != c.mode || exact != c.exact || s.Legacy() {
			t.Errorf("%s: mode %v, exact %v", c.name, s.Mode, exact)
		}
		if got := c.topo.Excluded(s.Mode); got != c.removed {
			t.Errorf("%s: removes %v, want %v", c.name, got, c.removed)
		}
	}
	s := Parse([]byte("version=2\nmode=cpu0\nexclude=01\n"))
	if s.Legacy() || !s.Migrate(windows) || s.Mode != cpu.CPU0 {
		t.Error("mode wins over exclude")
	}
}

func TestParse(t *testing.T) {
	d := Default()
	if d.Mode != cpu.Core0 || !d.CloseToTray || d.Lang != "auto" || d.Log || d.TrayHint {
		t.Errorf("defaults: %+v", d)
	}
	if s := Parse(nil); !reflect.DeepEqual(s, d) || s.Legacy() {
		t.Errorf("empty file: %+v", s)
	}
	bad := "mode=core9\r\nclose_to_tray=maybe\nlang=../../x\nlog=yes\nexclude=7\nversion=x\n= \n"
	if s := Parse([]byte(bad)); s.Mode != d.Mode || s.CloseToTray != d.CloseToTray || s.Lang != d.Lang || s.Log || s.Legacy() {
		t.Errorf("invalid values must fall back to the defaults: %+v", s)
	}
	s := Parse([]byte("version=9\r\nmode = core01\r\nclose_to_tray=0\r\nlang=de\r\nlog=1\r\ntray_hint=1\r\nfuture=x\r\n"))
	if s.Mode != cpu.Core01 || s.CloseToTray || s.Lang != "de" || !s.Log || !s.TrayHint {
		t.Errorf("%+v", s)
	}
	want := "version=9\nmode=core01\nclose_to_tray=0\nlang=de\nlog=1\ntray_hint=1\nfuture=x\n"
	if got := string(s.Format()); got != want {
		t.Errorf("a newer file must survive: %q", got)
	}
}

func TestLoadSave(t *testing.T) {
	file := filepath.Join(t.TempDir(), "new", "config")
	s, err := Load(file)
	if err != nil || !reflect.DeepEqual(s, Default()) {
		t.Fatalf("missing file: %+v, %v", s, err)
	}
	s.Lang = "pt"
	for range 2 { // create, then replace
		if err := s.Save(file); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := Load(file); err != nil || !reflect.DeepEqual(got, s) {
		t.Errorf("%+v, %v", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(file), "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

// A5: a write that cannot work must be reported and must not lose the old file.
func TestSaveFailure(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config")
	if err := os.Mkdir(file, 0o755); err != nil { // a directory where the file should go
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(file, "x"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Default().Save(file); err == nil {
		t.Error("saving over a directory must fail")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	if err := Default().Save(filepath.Join(file, "x", "config")); err == nil {
		t.Error("saving below a file must fail")
	}
}

func TestLoadRefusesHugeFiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(file, bytes.Repeat([]byte("mode=cpu0\n"), maxSize), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(file); err == nil || s.Mode != cpu.Core0 {
		t.Errorf("%+v, %v", s, err)
	}
}

// Whatever the file has, reading never panics and what is saved reads back the same.
func FuzzParse(f *testing.F) {
	f.Add([]byte("exclude=01\nclose_to_tray=0\nlang=de\n"))
	f.Add([]byte("version=2\nmode=cpu0\nlog=1\ntray_hint=1\nx\n=\n"))
	f.Add([]byte("version=99999999999999999999\nlang=\x00\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		s := Parse(b)
		s.Migrate(windows)
		again := Parse(s.Format())
		if !reflect.DeepEqual(s, again) {
			t.Fatalf("%q: %+v became %+v", b, s, again)
		}
	})
}
