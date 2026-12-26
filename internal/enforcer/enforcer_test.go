// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package enforcer

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
	"time"

	"coregui/internal/cpu"
)

type fakeProc struct {
	start    uint64
	mask     cpu.Mask
	openErr  error // for any access
	writeErr error // for write access
	setErr   error
}

// fakeSystem is an OS in memory.
type fakeSystem struct {
	topo    cpu.Topology
	topoErr error
	findErr error
	procs   map[int]*fakeProc

	limit cpu.Mask  // CPUs the OS really grants (0 = all)
	onSet func(int) // runs after each affinity change

	now         time.Time
	scans, sets int
	handles     int // open handles: must be 0 after every step
}

func newFake() *fakeSystem {
	return &fakeSystem{topo: cpu.NewTopology(0xFFFF, []cpu.Mask{0x3, 0xC, 0x30, 0xC0, 0x300, 0xC00, 0x3000, 0xC000}), procs: map[int]*fakeProc{}}
}

func (f *fakeSystem) clock() time.Time { return f.now }

func (f *fakeSystem) Topology() (cpu.Topology, error) { return f.topo, f.topoErr }

func (f *fakeSystem) Find() (pids []int, err error) {
	f.scans++
	for pid := range f.procs {
		pids = append(pids, pid)
	}
	slices.Sort(pids)
	return pids, f.findErr
}

func (f *fakeSystem) Open(pid int, write bool) (Process, error) {
	p, ok := f.procs[pid]
	switch {
	case !ok:
		return nil, ErrGone
	case p.openErr != nil:
		return nil, p.openErr
	case write && p.writeErr != nil:
		return nil, p.writeErr
	}
	f.handles++
	return &fakeHandle{f, p, pid, write}, nil
}

type fakeHandle struct {
	sys   *fakeSystem
	p     *fakeProc
	pid   int
	write bool
}

func (h *fakeHandle) Start() uint64               { return h.p.start }
func (h *fakeHandle) Affinity() (cpu.Mask, error) { return h.p.mask, nil }
func (h *fakeHandle) Close()                      { h.sys.handles-- }

func (h *fakeHandle) SetAffinity(m cpu.Mask) error {
	if !h.write {
		return errors.New("handle without write access")
	}
	h.sys.sets++
	if h.p.setErr != nil {
		return h.p.setErr
	}
	if h.p.mask = m; h.sys.limit != 0 {
		h.p.mask &= h.sys.limit
	}
	if h.sys.onSet != nil {
		h.sys.onSet(h.pid)
	}
	return nil
}

// step runs one step and checks what must hold after every one.
func step(t *testing.T, e *Enforcer, f *fakeSystem, want State) Status {
	t.Helper()
	s := e.Step()
	if s.State != want {
		t.Fatalf("state %v (%v), want %v", s.State, s.Err, want)
	}
	if f.handles != 0 {
		t.Fatalf("%d handles left open", f.handles)
	}
	return s
}

func TestOpenCloseReopen(t *testing.T) {
	f := newFake()
	e := New(f, cpu.Core0, f.clock)
	if s := step(t, e, f, Idle); s.Target != 0xFFFC || s.Excluded != 0b11 || len(s.PIDs) != 0 {
		t.Errorf("idle must still tell the plan: %+v", s)
	}
	f.procs[10] = &fakeProc{start: 1, mask: 0xFFFF}
	if s := step(t, e, f, Verified); s.Actual != 0xFFFC || !slices.Equal(s.PIDs, []int{10}) {
		t.Errorf("%+v", s)
	}
	scans, sets := f.scans, f.sets
	step(t, e, f, Verified)
	if f.scans != scans || f.sets != sets {
		t.Error("a steady state must neither scan nor set again")
	}
	delete(f.procs, 10)
	step(t, e, f, Idle)
	f.procs[11] = &fakeProc{start: 2, mask: 0xFFFF}
	if s := step(t, e, f, Verified); f.procs[11].mask != 0xFFFC || !slices.Equal(s.PIDs, []int{11}) {
		t.Errorf("%+v", s)
	}
}

func TestTwoProcesses(t *testing.T) {
	f := newFake()
	f.procs[10] = &fakeProc{start: 1, mask: 0xFFFF}
	f.procs[20] = &fakeProc{start: 2, mask: 0x00FF}
	e := New(f, cpu.Core01, f.clock)
	if s := step(t, e, f, Verified); f.procs[10].mask != 0xFFF0 || f.procs[20].mask != 0xFFF0 || len(s.PIDs) != 2 {
		t.Errorf("%+v", s)
	}
	f.procs[20].mask, f.procs[20].writeErr = 0xFFFF, fs.ErrPermission
	step(t, e, f, NoPermission)
	delete(f.procs, 20)
	if s := step(t, e, f, Verified); !slices.Equal(s.PIDs, []int{10}) {
		t.Errorf("%+v", s)
	}
}

// B1: the PID of a closed CS2 may be given to another process. It must not be touched.
func TestReusedPID(t *testing.T) {
	f := newFake()
	f.procs[10] = &fakeProc{start: 1, mask: 0xFFFF}
	e := New(f, cpu.Core0, f.clock)
	step(t, e, f, Verified)

	// Another CS2 with the same PID is a new process.
	f.procs[10] = &fakeProc{start: 2, mask: 0xFFFF}
	step(t, e, f, Verified)

	// Reused between the check and the change: Open sees another creation time.
	f.procs[10] = &fakeProc{start: 3, mask: 0xFFFF}
	step(t, e, f, Verified)
	other := &fakeProc{start: 4, mask: 0xFFFF}
	e.SetMode(cpu.Core01)
	e.OnApplying = func(Status) { f.procs[10] = other }
	if s := step(t, e, f, Idle); other.mask != 0xFFFF {
		t.Errorf("a process with a reused PID was changed: %+v", s)
	}
}

func TestErrors(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name  string
		setup func(*fakeSystem, *fakeProc)
		want  State
		err   error
	}{
		{"write denied", func(_ *fakeSystem, p *fakeProc) { p.writeErr = fs.ErrPermission }, NoPermission, fs.ErrPermission},
		{"any access denied", func(_ *fakeSystem, p *fakeProc) { p.openErr = fs.ErrPermission }, NoPermission, fs.ErrPermission},
		{"set fails", func(_ *fakeSystem, p *fakeProc) { p.setErr = boom }, Failed, boom},
		{"process list fails", func(f *fakeSystem, _ *fakeProc) { f.findErr = boom }, Failed, boom},
		{"rejected", func(f *fakeSystem, p *fakeProc) { f.limit = 0b1 }, Failed, ErrRejected},
		{"one core", func(f *fakeSystem, _ *fakeProc) { f.topo = cpu.NewTopology(0b11, []cpu.Mask{0b11}) }, Failed, cpu.ErrNotEnough},
		{"topology fails", func(f *fakeSystem, _ *fakeProc) { f.topo, f.topoErr = cpu.Topology{}, boom }, Failed, boom},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			p := &fakeProc{start: 1, mask: 0xFFFF}
			f.procs[10] = p
			c.setup(f, p)
			e := New(f, cpu.Core0, f.clock)
			for range 2 {
				if s := step(t, e, f, c.want); !errors.Is(s.Err, c.err) {
					t.Errorf("error %v, want %v", s.Err, c.err)
				}
			}
			// Once the cause is gone, it recovers by itself.
			good := newFake()
			f.topo, f.topoErr, f.findErr, f.limit = good.topo, nil, nil, 0
			f.procs = map[int]*fakeProc{11: {start: 5, mask: 0xFFFF}}
			if c.err != cpu.ErrNotEnough {
				step(t, e, f, Verified)
			}
		})
	}
}

// A2: with more than 64 CPUs nothing is applied, and the state says why.
func TestUnsupported(t *testing.T) {
	f := newFake()
	f.topo, f.topoErr = cpu.Topology{}, cpu.ErrTooMany
	f.procs[10] = &fakeProc{start: 1, mask: 0}
	e := New(f, cpu.Core0, f.clock)
	step(t, e, f, Unsupported)
	if f.sets != 0 || f.scans != 0 {
		t.Error("an unsupported machine must be left alone")
	}
}

// A3: changing the option reports Applying with the new mode, never an old result.
func TestChangeMode(t *testing.T) {
	f := newFake()
	f.procs[10] = &fakeProc{start: 1, mask: 0xFFFF}
	e := New(f, cpu.Core0, f.clock)
	var seen []Status
	e.OnApplying = func(s Status) { seen = append(seen, s) }
	step(t, e, f, Verified)
	e.SetMode(cpu.Core01)
	s := step(t, e, f, Verified)
	if s.Mode != cpu.Core01 || s.Actual != 0xFFF0 || s.Target != 0xFFF0 {
		t.Errorf("%+v", s)
	}
	if len(seen) != 2 || seen[1].State != Applying || seen[1].Mode != cpu.Core01 || seen[1].Actual != 0 {
		t.Errorf("%+v", seen)
	}
}

// A failure that repeats must not blink between Applying and the failure.
func TestApplyingIsReportedOnce(t *testing.T) {
	f := newFake()
	f.procs[10] = &fakeProc{start: 1, mask: 0xFFFF, writeErr: fs.ErrPermission}
	e := New(f, cpu.Core0, f.clock)
	n := 0
	e.OnApplying = func(Status) { n++ }
	for range 5 {
		step(t, e, f, NoPermission)
	}
	if n != 1 {
		t.Errorf("Applying reported %d times", n)
	}
}

func TestStatusEqual(t *testing.T) {
	a := Status{State: Verified, PIDs: []int{1}, Actual: 2, Err: errors.New("x")}
	b := a
	b.PIDs, b.Err = []int{1}, errors.New("x")
	if !a.Equal(b) {
		t.Error("same content must be equal")
	}
	b.PIDs = []int{2}
	if a.Equal(b) {
		t.Error("different PIDs")
	}
	if b = a; b.Equal(Status{}) {
		t.Error("different states")
	}
}

// D2: pausing and leaving give CS2 back exactly what it had.
func TestPauseRestores(t *testing.T) {
	f := newFake()
	f.procs[10] = &fakeProc{start: 1, mask: 0x0FFF}
	e := New(f, cpu.Core0, f.clock)
	step(t, e, f, Verified)
	e.SetMode(cpu.Core01) // the original must survive a change of mode
	step(t, e, f, Verified)
	e.SetPaused(true)
	step(t, e, f, Paused)
	if got := f.procs[10].mask; got != 0x0FFF {
		t.Fatalf("paused: %#x", got)
	}
	sets := f.sets
	f.procs[11] = &fakeProc{start: 2, mask: 0xFFFF}
	step(t, e, f, Paused)
	if f.sets != sets {
		t.Error("a paused enforcer must not change anything")
	}
	if e.Preview().State != Paused {
		t.Error("Preview must say paused")
	}
	e.SetPaused(false)
	step(t, e, f, Verified)
	if f.procs[10].mask != 0xFFF0 || f.procs[11].mask != 0xFFF0 {
		t.Errorf("resumed: %#x, %#x", f.procs[10].mask, f.procs[11].mask)
	}
	e.Restore()
	if f.procs[10].mask != 0x0FFF || f.procs[11].mask != 0xFFFF {
		t.Errorf("exit: %#x, %#x", f.procs[10].mask, f.procs[11].mask)
	}
}

func TestRestoreOnlyItsOwnMask(t *testing.T) {
	f := newFake()
	f.procs[10] = &fakeProc{start: 1, mask: 0xFFFF}
	f.procs[20] = &fakeProc{start: 2, mask: 0xFFFC} // already right: never changed by CoreGUI
	f.procs[30] = &fakeProc{start: 3, mask: 0xFFFF}
	f.procs[40] = &fakeProc{start: 4, mask: 0xFFFF}
	e := New(f, cpu.Core0, f.clock)
	step(t, e, f, Verified)
	f.procs[10].mask = 0x00F0                       // changed by hand since then
	f.procs[30] = &fakeProc{start: 9, mask: 0xFFFC} // another process with the same PID
	f.procs[40].writeErr = fs.ErrPermission         // cannot be restored
	sets := f.sets
	e.Restore()
	if f.sets != sets || f.procs[10].mask != 0x00F0 || f.procs[20].mask != 0xFFFC || f.procs[30].mask != 0xFFFC {
		t.Error("Restore changed a mask that was not CoreGUI's")
	}
	if f.handles != 0 {
		t.Errorf("%d handles left open", f.handles)
	}
}

// B2: another program that keeps undoing the change is not fought forever.
func TestConflict(t *testing.T) {
	f := newFake()
	p := &fakeProc{start: 1, mask: 0xFFFF}
	f.procs[10] = p
	e := New(f, cpu.Core0, f.clock)
	poll := func(want State) {
		t.Helper()
		step(t, e, f, want)
		f.now = f.now.Add(3 * time.Second)
	}
	undo := func() { p.mask = 0xFFFF } // what the other program does

	poll(Verified)
	undo()
	poll(Verified) // first and second reversal: just fix it
	undo()
	poll(Verified)
	undo()
	sets := f.sets
	poll(Conflict)
	if f.sets != sets {
		t.Error("the third reversal must start a pause, not another change")
	}
	for i := 0; i < 1200; i++ { // one hour against a stubborn program
		undo()
		poll(Conflict)
	}
	if n := f.sets - sets; n < 10 || n > 16 {
		t.Errorf("%d attempts in one hour, want about 14 (30 s, 1, 2, 4 min, then every 5)", n)
	}

	// The other program gives up: the next attempt holds, and the conflict ends.
	for i := 0; p.mask != 0xFFFC; i++ {
		if i > 100 {
			t.Fatal("never tried again")
		}
		poll(Conflict)
	}
	for range 19 { // still within a minute
		poll(Conflict)
	}
	poll(Verified)
	undo()
	poll(Verified) // and it counts from zero again
}

func TestConflictEndsByHand(t *testing.T) {
	f := newFake()
	p := &fakeProc{start: 1, mask: 0xFFFF}
	f.procs[10] = p
	e := New(f, cpu.Core0, f.clock)
	fight := func() {
		for range 4 {
			p.mask = 0xFFFF
			e.Step()
		}
		step(t, e, f, Conflict)
	}
	fight()
	e.Retry()
	step(t, e, f, Verified)
	fight()
	e.SetMode(cpu.Core01)
	step(t, e, f, Verified)
	if p.mask != 0xFFF0 {
		t.Errorf("%#x", p.mask)
	}
}

// Changes now and then (Task Manager, a game update) are not a conflict.
func TestRareReversalsAreFixed(t *testing.T) {
	f := newFake()
	p := &fakeProc{start: 1, mask: 0xFFFF}
	f.procs[10] = p
	e := New(f, cpu.Core0, f.clock)
	for range 50 {
		p.mask = 0xFFFF
		step(t, e, f, Verified)
		f.now = f.now.Add(40 * time.Second)
	}
}

// B7: a Linux cpuset grants fewer CPUs than asked for. That is not an error, and the
// change must not be repeated at every step.
func TestCpuset(t *testing.T) {
	f := newFake()
	f.limit = 0x000F
	f.procs[10] = &fakeProc{start: 1, mask: 0x000F}
	e := New(f, cpu.Core0, f.clock)
	for range 5 {
		if s := step(t, e, f, Verified); s.Actual != 0x000C {
			t.Fatalf("%+v", s)
		}
	}
	if f.sets != 1 {
		t.Errorf("%d changes, want 1", f.sets)
	}
	e.Restore()
	if f.procs[10].mask != 0x000F {
		t.Errorf("restored %#x", f.procs[10].mask)
	}
}
