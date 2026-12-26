// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"coregui/internal/cpu"
	"coregui/internal/enforcer"
)

const fakeEnv = "COREGUI_FAKE_CS2"

// TestMain lets a copy of the test binary play the role of CS2: a process with the
// right name that only sleeps.
func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) != "" {
		_, _ = os.Stdout.WriteString("ready\n")
		time.Sleep(time.Minute)
		return
	}
	os.Exit(m.Run())
}

// startFakeCS2 runs a fake CS2 and returns its PID and a function that kills it.
func startFakeCS2(t *testing.T) (pid int, kill func()) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	name := "cs2"
	if runtime.GOOS == "windows" {
		name = "cs2.exe"
	}
	fake := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(fake, b, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(fake)
	cmd.Env = append(os.Environ(), fakeEnv+"=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	kill = func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
	t.Cleanup(kill)
	if _, err := io.ReadFull(out, make([]byte, 6)); err != nil { // "ready\n"
		t.Fatal(err)
	}
	return cmd.Process.Pid, kill
}

// onlyFake is the real system restricted to the fake processes of the test: it never
// touches a real CS2 that may be running on this machine.
type onlyFake struct {
	system
	pids []int
}

func (o onlyFake) Find() ([]int, error) {
	all, err := o.system.Find()
	return slices.DeleteFunc(all, func(pid int) bool { return !slices.Contains(o.pids, pid) }), err
}

func newTestEnforcer(t *testing.T, mode cpu.Mode, pids ...int) *enforcer.Enforcer {
	t.Helper()
	e := enforcer.New(onlyFake{pids: pids}, mode, time.Now)
	if e.Topology().All().Count() < 2 {
		t.Skipf("needs at least 2 CPUs, has %v", e.Topology())
	}
	return e
}

func TestRealAffinity(t *testing.T) {
	pid, kill := startFakeCS2(t)
	e := newTestEnforcer(t, cpu.CPU0, pid)
	all := e.Topology().All()
	if got := osAffinity(t, pid); got != all {
		t.Skipf("the test itself is restricted to CPU %v of %v", got, all)
	}

	for _, o := range e.Topology().Options() {
		if !o.Enabled {
			continue
		}
		e.SetMode(o.Mode)
		s := e.Step()
		got := osAffinity(t, pid)
		if s.State != enforcer.Verified || got != all&^o.Excluded || s.Actual != got || !slices.Equal(s.PIDs, []int{pid}) {
			t.Errorf("%v: %+v, but the system says %v", o.Mode, s, got)
		}
	}

	e.SetPaused(true)
	if got := osAffinity(t, pid); got != all {
		t.Errorf("paused: the system says %v, want %v", got, all)
	}
	e.SetPaused(false)
	if s := e.Step(); s.State != enforcer.Verified {
		t.Errorf("resumed: %+v", s)
	}
	e.Restore()
	if got := osAffinity(t, pid); got != all {
		t.Errorf("exit: the system says %v, want %v", got, all)
	}

	kill()
	if s := e.Step(); s.State != enforcer.Idle {
		t.Errorf("after CS2 closed: %+v", s)
	}
}

// Open must refuse everything that is not a running CS2.
func TestOpenOnlyCS2(t *testing.T) {
	if _, err := (system{}).Open(os.Getpid(), false); !errors.Is(err, enforcer.ErrGone) {
		t.Errorf("this process: %v", err)
	}
	pid, kill := startFakeCS2(t)
	p, err := system{}.Open(pid, true)
	if err != nil || p.Start() == 0 {
		t.Fatalf("fake CS2: %v", err)
	}
	p.Close()
	kill()
	if _, err := (system{}).Open(pid, false); !errors.Is(err, enforcer.ErrGone) {
		t.Errorf("closed CS2: %v", err)
	}
}

// B1: a PID and its start time identify a process, so two processes with the same name
// are told apart.
func TestStartTimeIsUnique(t *testing.T) {
	a, _ := startFakeCS2(t)
	time.Sleep(20 * time.Millisecond) // Linux counts in 10 ms ticks
	b, _ := startFakeCS2(t)
	var start [2]uint64
	for i, pid := range []int{a, b} {
		for range 2 { // and it does not change
			p, err := system{}.Open(pid, false)
			if err != nil {
				t.Fatal(err)
			}
			if start[i] != 0 && start[i] != p.Start() {
				t.Error("the start time changed")
			}
			start[i] = p.Start()
			p.Close()
		}
	}
	if start[0] == start[1] {
		t.Error("two processes with the same start time")
	}
}

func TestRealTopology(t *testing.T) {
	topo, err := system{}.Topology()
	if err != nil {
		t.Fatal(err)
	}
	if n := topo.All().Count(); n == 0 || n < runtime.NumCPU() {
		t.Errorf("%d CPUs, Go sees %d", n, runtime.NumCPU())
	}
	t.Logf("%d physical cores, CPU %v; options %+v", len(topo.Cores), topo.All(), topo.Options())
}
