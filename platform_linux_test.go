// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"golang.org/x/sys/unix"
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

// B8: only a held lock means "already running", and each user has their own.
func TestSingleInstance(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if !acquireSingleInstance() {
		t.Fatal("first instance refused")
	}
	first := instanceLock
	if acquireSingleInstance() {
		t.Error("second instance accepted")
	}
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir()) // another user
	if !acquireSingleInstance() {
		t.Error("another user must not be affected")
	}
	instanceLock.Close()
	first.Close()

	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(t.TempDir(), "missing"))
	if !acquireSingleInstance() || instanceLock != nil {
		t.Error("a broken lock must not look like a running instance")
	}
	link := filepath.Join(t.TempDir(), "lock")
	if err := os.Symlink("/etc/hostname", link); err != nil {
		t.Fatal(err)
	}
	if _, err := lockFile(link); err == nil || errors.Is(err, unix.EWOULDBLOCK) {
		t.Errorf("symbolic link followed: %v", err)
	}
}

// B7: runs for real under "docker run --cpuset-cpus" or a systemd slice with AllowedCPUs.
func TestRealCpuset(t *testing.T) {
	pid, _ := startFakeCS2(t)
	allowed := osAffinity(t, pid)
	e := newTestEnforcer(t, cpu.CPU0, pid)
	if allowed == e.Topology().All() || allowed.Count() < 2 || !allowed.Has(0) {
		t.Skipf("needs a cpuset with CPU 0 and at least another one, has %v", allowed)
	}
	for range 3 {
		if s := e.Step(); s.State != enforcer.Verified || s.Actual != allowed&^1 || osAffinity(t, pid) != s.Actual {
			t.Fatalf("%+v, allowed %v", s, allowed)
		}
	}
}
