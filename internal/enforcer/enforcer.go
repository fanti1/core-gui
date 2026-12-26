// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package enforcer keeps the chosen CPUs away from CS2: it finds the process, applies
// the target affinity and reads it back to verify.
//
// It is a state machine advanced by Step. It has no OS calls of its own: they come
// from a System, so tests can fake them.
package enforcer

import (
	"errors"
	"io/fs"
	"slices"

	"coregui/internal/cpu"
)

var (
	// ErrGone means that a PID is not a running CS2 (anymore).
	ErrGone = errors.New("not a running CS2")
	// ErrRejected means the OS accepted the call but the affinity did not change.
	ErrRejected = errors.New("rejected")
)

// Process is one CS2 process, already checked to be CS2. Every call acts on that very
// process, even if its PID is reused meanwhile.
type Process interface {
	Start() uint64 // creation time: together with the PID it is unique
	Affinity() (cpu.Mask, error)
	SetAffinity(cpu.Mask) error
	Close()
}

// System is everything the enforcer needs from the OS.
type System interface {
	// Find lists the PIDs of the running CS2 processes (full scan).
	Find() ([]int, error)
	// Open checks that pid is a running CS2 (else ErrGone). Only with write can
	// SetAffinity be called: reading needs fewer rights.
	Open(pid int, write bool) (Process, error)
	Topology() (cpu.Topology, error)
}

type State int

const (
	Idle         State = iota // CS2 is not running
	Applying                  // about to change the affinity
	Verified                  // affinity applied and read back
	Paused                    // the user asked to leave CS2 alone
	NoPermission              // the OS denies access to CS2
	Unsupported               // this machine cannot be described by a mask
	Failed                    // could not apply or verify, see Err
	NumStates
)

// Status is one immutable result. It carries the mode it was computed for, so texts
// never mix a new choice with an old result.
type Status struct {
	State    State
	Mode     cpu.Mode
	Topology cpu.Topology
	Excluded cpu.Mask // CPUs the mode removes on this machine
	Target   cpu.Mask // CPUs CS2 should use
	PIDs     []int
	Actual   cpu.Mask // affinity read back from CS2 (Verified)
	Err      error
}

func (s Status) Equal(o Status) bool {
	return s.State == o.State && s.Mode == o.Mode && s.Excluded == o.Excluded && s.Target == o.Target &&
		s.Actual == o.Actual && errText(s.Err) == errText(o.Err) &&
		slices.Equal(s.PIDs, o.PIDs) && s.Topology.Equal(o.Topology)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// proc is what is known about one CS2 process.
type proc struct {
	pid   int
	start uint64

	cur    cpu.Mask // affinity read by the current step
	curErr error
	tried  cpu.Mask // last target, to report Applying only once per change

	applied  cpu.Mask // what CoreGUI set last (0 if it never changed this process)
	original cpu.Mask // what the process had before that
}

// Enforcer is used by one goroutine at a time.
type Enforcer struct {
	// OnApplying, if set, is called right before an affinity change.
	OnApplying func(Status)

	sys     System
	mode    cpu.Mode
	paused  bool
	topo    cpu.Topology
	topoErr error
	// procs caches the processes found by the last full scan. While they are still
	// alive, each step only re-verifies them instead of listing every process.
	procs []*proc
}

func New(sys System, mode cpu.Mode) *Enforcer {
	e := &Enforcer{sys: sys, mode: mode}
	e.topo, e.topoErr = sys.Topology()
	return e
}

// Topology returns the CPUs of this machine (empty if unknown).
func (e *Enforcer) Topology() cpu.Topology { return e.topo }

// SetMode changes what to remove. The next Step applies it.
func (e *Enforcer) SetMode(m cpu.Mode) { e.mode = m }

// SetPaused stops or resumes the changes. Pausing gives CS2 its previous CPUs back.
func (e *Enforcer) SetPaused(on bool) {
	if on {
		e.Restore()
	}
	e.paused = on
}

// Restore undoes what CoreGUI did: each process gets the affinity it had before, but
// only if it still has the one CoreGUI set. Anything else is somebody's newer choice.
func (e *Enforcer) Restore() {
	for _, p := range e.procs {
		e.restore(p)
	}
	e.procs = nil
}

func (e *Enforcer) restore(p *proc) {
	if p.applied == 0 || p.applied == p.original {
		return
	}
	h, err := e.open(p, true)
	if err != nil {
		return // closed, so there is nothing to restore
	}
	defer h.Close()
	if cur, err := h.Affinity(); err == nil && cur == p.applied {
		_ = h.SetAffinity(p.original)
	}
}

// Preview describes the current mode before the next Step has checked anything.
func (e *Enforcer) Preview() Status {
	switch {
	case e.topoErr != nil:
		return e.status(failure(e.topoErr), e.topoErr)
	case e.paused:
		return e.status(Paused, nil)
	case len(e.procs) > 0:
		return e.status(Applying, nil)
	}
	return e.status(Idle, nil)
}

// status returns a Status filled with everything but the result.
func (e *Enforcer) status(st State, err error) Status {
	s := Status{State: st, Mode: e.mode, Topology: e.topo, Excluded: e.topo.Excluded(e.mode), Err: err}
	s.Target, _ = cpu.Target(e.topo.All(), s.Excluded)
	for _, p := range e.procs {
		s.PIDs = append(s.PIDs, p.pid)
	}
	return s
}

// failure returns the state that describes an error.
func failure(err error) State {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return NoPermission
	case errors.Is(err, cpu.ErrTooMany):
		return Unsupported
	}
	return Failed
}

// Step finds CS2, removes the excluded CPUs if needed and verifies the result.
func (e *Enforcer) Step() Status {
	if e.topoErr != nil && !errors.Is(e.topoErr, cpu.ErrTooMany) {
		e.topo, e.topoErr = e.sys.Topology() // may have been a passing failure
	}
	if e.topoErr != nil {
		return e.status(failure(e.topoErr), e.topoErr)
	}
	if e.paused {
		return e.status(Paused, nil)
	}
	if err := e.track(); err != nil {
		return e.status(Failed, err)
	}
	if len(e.procs) == 0 {
		return e.status(Idle, nil)
	}
	want, err := cpu.Target(e.topo.All(), e.topo.Excluded(e.mode))
	if err != nil {
		return e.status(Failed, err)
	}

	result := e.status(Verified, nil)
	for _, p := range slices.Clone(e.procs) {
		actual, err := e.enforce(p, want)
		if errors.Is(err, ErrGone) { // closed meanwhile
			e.forget(p)
			continue
		}
		result.Actual |= actual
		if err != nil {
			result.State, result.Err = failure(err), err
		}
	}
	if len(e.procs) == 0 {
		return e.status(Idle, nil)
	}
	result.PIDs = e.status(Idle, nil).PIDs
	return result
}

// track updates procs and reads their affinity. It lists the system's processes only if a known one is gone.
func (e *Enforcer) track() error {
	if len(e.procs) > 0 && !slices.ContainsFunc(e.procs, func(p *proc) bool { return !e.read(p) }) {
		return nil
	}
	pids, err := e.sys.Find()
	if err != nil {
		return err
	}
	var procs []*proc
	for _, pid := range pids {
		h, err := e.sys.Open(pid, false)
		if errors.Is(err, ErrGone) {
			continue
		}
		p := &proc{pid: pid}
		if err == nil {
			p.start = h.Start()
		}
		for _, old := range e.procs {
			if old.pid == p.pid && old.start == p.start {
				p = old
			}
		}
		p.curErr = err // not nil: keep the process, enforce reports the reason
		if err == nil {
			p.cur, p.curErr = h.Affinity()
			h.Close()
		}
		procs = append(procs, p)
	}
	e.procs = procs
	return nil
}

// read updates the affinity of p. It returns false if p is not running anymore.
func (e *Enforcer) read(p *proc) bool {
	h, err := e.open(p, false)
	if err != nil {
		return false
	}
	p.cur, p.curErr = h.Affinity()
	h.Close()
	return true
}

// open opens p, or returns ErrGone if its PID now belongs to another process.
func (e *Enforcer) open(p *proc, write bool) (Process, error) {
	h, err := e.sys.Open(p.pid, write)
	if err != nil {
		return nil, err
	}
	if h.Start() != p.start {
		h.Close()
		return nil, ErrGone
	}
	return h, nil
}

func (e *Enforcer) forget(p *proc) {
	e.procs = slices.DeleteFunc(e.procs, func(o *proc) bool { return o == p })
}

// enforce makes p use exactly the CPUs in want and returns the affinity it ended with.
func (e *Enforcer) enforce(p *proc, want cpu.Mask) (cpu.Mask, error) {
	if p.curErr == nil && p.cur == want {
		p.tried = want
		return want, nil
	}
	if p.tried != want && e.OnApplying != nil {
		e.OnApplying(e.status(Applying, nil))
	}
	p.tried = want
	// One handle for everything below: what is checked is what is changed.
	h, err := e.open(p, true)
	if err != nil {
		return p.cur, err
	}
	defer h.Close()
	before, err := h.Affinity()
	if err != nil {
		return p.cur, err
	}
	if err := h.SetAffinity(want); err != nil {
		return before, err
	}
	cur, err := h.Affinity()
	if err == nil {
		if p.applied == 0 {
			p.original = before
		}
		p.applied = cur
	}
	if err == nil && cur != want {
		err = ErrRejected
	}
	return cur, err
}
