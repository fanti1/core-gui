// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/ui"
)

// fakePlatform is an OS in memory with at most one CS2.
type fakePlatform struct {
	mu        sync.Mutex
	open      bool
	mask      cpu.Mask
	onSet     func()
	auto      autostart.State
	autoErr   error
	languages []string
}

var topo = cpu.NewTopology(0xFF, []cpu.Mask{0x3, 0xC, 0x30, 0xC0})

func (f *fakePlatform) Topology() (cpu.Topology, error) { return topo, nil }
func (f *fakePlatform) Find() ([]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.open {
		return []int{7}, nil
	}
	return nil, nil
}
func (f *fakePlatform) Open(int, bool) (enforcer.Process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.open {
		return nil, enforcer.ErrGone
	}
	return f, nil
}
func (f *fakePlatform) Start() uint64 { return 1 }
func (f *fakePlatform) Close()        {}
func (f *fakePlatform) Affinity() (cpu.Mask, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mask, nil
}
func (f *fakePlatform) SetAffinity(m cpu.Mask) error {
	f.mu.Lock()
	f.mask = m
	hook := f.onSet
	f.onSet = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	return nil
}
func (f *fakePlatform) Languages() []string        { return f.languages }
func (f *fakePlatform) Autostart() autostart.State { return f.auto }
func (f *fakePlatform) SetAutostart(on bool) error {
	if f.autoErr != nil {
		return f.autoErr
	}
	f.auto = autostart.Off
	if on {
		f.auto = autostart.On
	}
	return nil
}

type fixture struct {
	*App
	sys    *fakePlatform
	file   string
	tick   chan time.Time
	mu     sync.Mutex
	states []*ui.State // every published snapshot
}

func start(t *testing.T, sys *fakePlatform, content string) *fixture {
	t.Helper()
	f := &fixture{sys: sys, file: filepath.Join(t.TempDir(), "coregui", "config"), tick: make(chan time.Time)}
	if content != "" {
		if err := os.MkdirAll(filepath.Dir(f.file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ready := make(chan struct{})
	f.App = New(sys, f.file, "test", func() {
		select {
		case <-ready:
		default:
			return
		}
		f.mu.Lock()
		f.states = append(f.states, f.State())
		f.mu.Unlock()
	})
	close(ready)
	go f.Run(f.tick)
	t.Cleanup(func() {
		select {
		case <-f.done:
		default:
			f.Close(5 * time.Second)
		}
	})
	return f
}

// sync waits until everything queued so far was done and CS2 was checked again.
func (f *fixture) sync() *ui.State {
	done := make(chan struct{})
	f.do(func() { close(done) })
	<-done
	f.tick <- time.Time{} // received only after the step that follows
	return f.State()
}

func (f *fixture) saved(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(f.file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNewInstallation(t *testing.T) {
	f := start(t, &fakePlatform{languages: []string{"pt-BR"}}, "")
	s := f.sync()
	if s.Settings.Mode != cpu.Core0 || s.Status.State != enforcer.Idle || s.Status.Excluded != 0b11 || s.Lang.Code != "pt" {
		t.Errorf("%+v", s)
	}
	if _, err := os.Stat(f.file); err == nil {
		t.Error("nothing changed, so nothing should be saved")
	}
}

func TestMigrationIsSaved(t *testing.T) {
	f := start(t, &fakePlatform{open: true, mask: 0xFF}, "exclude=01\nclose_to_tray=0\nlang=en\n")
	s := f.sync()
	if s.Settings.Mode != cpu.Core0 || s.Settings.CloseToTray || s.Status.Actual != 0xFC {
		t.Errorf("%+v", s)
	}
	if got := f.saved(t); !strings.HasPrefix(got, "version=2\nmode=core0\n") {
		t.Errorf("saved %q", got)
	}
}

// A6: quick clicks are applied in order, and the last one wins everywhere.
func TestQuickClicks(t *testing.T) {
	sys := &fakePlatform{open: true, mask: 0xFF}
	f := start(t, sys, "")
	for i := range 200 {
		f.SetMode([]cpu.Mode{cpu.Core0, cpu.CPU0, cpu.Core01}[i%3])
	}
	f.SetMode(cpu.CPU0)
	s := f.sync()
	if s.Settings.Mode != cpu.CPU0 || s.Status.Mode != cpu.CPU0 || s.Status.Actual != 0xFE || sys.mask != 0xFE {
		t.Errorf("%+v, mask %#x", s, sys.mask)
	}
	if got := f.saved(t); !strings.Contains(got, "mode=cpu0\n") {
		t.Errorf("saved %q", got)
	}
}

// A3: no snapshot may ever claim a verified result for a mode it was not made for.
func TestSnapshotsAreConsistent(t *testing.T) {
	sys := &fakePlatform{open: true, mask: 0xFF}
	f := start(t, sys, "")
	f.sync()
	// The option changes again while the previous change is being applied.
	sys.mu.Lock()
	sys.onSet = func() { f.SetMode(cpu.CPU0) }
	sys.mu.Unlock()
	f.SetMode(cpu.Core01)
	f.sync()
	if s := f.sync(); s.Status.State != enforcer.Verified || s.Status.Mode != cpu.CPU0 || sys.mask != 0xFE {
		t.Errorf("%+v", s.Status)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	applying := false
	for _, s := range f.states {
		applying = applying || s.Status.State == enforcer.Applying
		if s.Status.State == enforcer.Verified && (s.Status.Actual&topo.Excluded(s.Status.Mode) != 0 || s.Status.Mode != s.Settings.Mode) {
			t.Errorf("inconsistent snapshot: settings %v, status %+v", s.Settings.Mode, s.Status)
		}
	}
	if !applying {
		t.Error("the change was never shown as being applied")
	}
}

// A5: failures reach the user, and go away once the same action works.
func TestFailuresAreShown(t *testing.T) {
	sys := &fakePlatform{autoErr: errors.New("registry is locked")}
	f := start(t, sys, "")
	f.ToggleAutostart()
	if s := f.sync(); s.Notice == nil || s.Notice.Key != "autostart_failed" || s.Autostart != autostart.Off {
		t.Fatalf("%+v", s.Notice)
	}
	f.do(func() { sys.autoErr = nil })
	f.ToggleAutostart()
	if s := f.sync(); s.Notice != nil || s.Autostart != autostart.On {
		t.Fatalf("%+v", s.Notice)
	}

	if err := os.MkdirAll(filepath.Join(f.file, "x"), 0o755); err != nil { // cannot be replaced
		t.Fatal(err)
	}
	f.ToggleCloseToTray()
	if s := f.sync(); s.Notice == nil || s.Notice.Key != "save_failed" || s.Settings.CloseToTray {
		t.Fatalf("%+v", s.Notice)
	}
	if err := os.RemoveAll(f.file); err != nil {
		t.Fatal(err)
	}
	f.SetLanguage("de")
	if s := f.sync(); s.Notice != nil || s.Lang.Code != "de" || !strings.Contains(f.saved(t), "close_to_tray=0\nlang=de\n") {
		t.Errorf("%+v", s)
	}
}

func TestUnreadableSettings(t *testing.T) {
	file := t.TempDir() // a directory is not a settings file
	a := New(&fakePlatform{}, file, "test", func() {})
	if s := a.State(); s.Notice == nil || s.Notice.Key != "load_failed" {
		t.Errorf("%+v", s.Notice)
	}
}

// A4: clicking an entry that points elsewhere repairs it instead of removing it.
func TestAutostartRepair(t *testing.T) {
	for _, st := range []autostart.State{autostart.Moved, autostart.Off} {
		f := start(t, &fakePlatform{auto: st}, "")
		f.ToggleAutostart()
		if s := f.sync(); s.Autostart != autostart.On {
			t.Errorf("from %v to %v", st, s.Autostart)
		}
	}
	sys := &fakePlatform{}
	f := start(t, sys, "")
	f.do(func() { sys.auto = autostart.Disabled }) // changed by another program
	f.Refresh()
	if s := f.sync(); s.Autostart != autostart.Disabled {
		t.Errorf("Refresh missed the change: %v", s.Autostart)
	}
}

func TestPolling(t *testing.T) {
	sys := &fakePlatform{mask: 0xFF}
	f := start(t, sys, "")
	if s := f.sync(); s.Status.State != enforcer.Idle {
		t.Fatalf("%+v", s.Status)
	}
	sys.mu.Lock()
	sys.open = true
	sys.mu.Unlock()
	f.tick <- time.Time{}
	if s := f.sync(); s.Status.State != enforcer.Verified || s.Status.Actual != 0xFC {
		t.Errorf("%+v", s.Status)
	}
	f.Close(5 * time.Second)
	f.SetMode(cpu.CPU0) // must not block after Close
}

// D2
func TestPauseAndExitRestore(t *testing.T) {
	sys := &fakePlatform{open: true, mask: 0x7F}
	f := start(t, sys, "")
	f.sync()
	f.TogglePause()
	if s := f.sync(); s.Status.State != enforcer.Paused || sys.mask != 0x7F {
		t.Fatalf("paused: %+v, mask %#x", s.Status, sys.mask)
	}
	f.TogglePause()
	if s := f.sync(); s.Status.State != enforcer.Verified || sys.mask != 0xFC {
		t.Fatalf("resumed: %+v, mask %#x", s.Status, sys.mask)
	}
	f.Close(5 * time.Second)
	if sys.mask != 0x7F {
		t.Errorf("exit left %#x", sys.mask)
	}
}

func TestLogAndHint(t *testing.T) {
	f := start(t, &fakePlatform{}, "")
	logFile := filepath.Join(filepath.Dir(f.file), "coregui.log")
	f.SetMode(cpu.CPU0)
	f.sync()
	if _, err := os.Stat(logFile); err == nil {
		t.Error("the log must be off by default")
	}
	f.ToggleLog()
	f.TogglePause()
	f.TogglePause()
	f.TrayHintShown()
	if s := f.sync(); !s.Settings.Log || !s.Settings.TrayHint || len(s.Events) == 0 {
		t.Errorf("%+v", s)
	}
	b, err := os.ReadFile(logFile)
	if err != nil || !strings.Contains(string(b), "log file on: true") || !strings.Contains(string(b), "paused, mode cpu0") {
		t.Errorf("%q, %v", b, err)
	}
	f.Report("copy_failed", &os.PathError{Op: "open", Path: `C:\Users\someone`, Err: errors.New("busy")})
	s := f.sync()
	if s.Notice == nil || strings.Contains(strings.Join(s.Events, "\n"), "someone") {
		t.Errorf("%+v", s)
	}
	if f.Report("copy_failed", nil); f.sync().Notice != nil {
		t.Error("the notice must go away once it works")
	}
}
