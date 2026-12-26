// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package enforcer finds CS2, applies the target affinity and reads it back to verify.
// It has no OS calls of its own: they come from a System, so tests can fake them.
package enforcer

import (
	"errors"

	"coregui/internal/cpu"
)

// ErrRejected means the OS accepted the call but the affinity did not change.
var ErrRejected = errors.New("rejected")

// System is everything the enforcer needs from the OS.
type System interface {
	Find() []int            // PIDs of the running CS2 processes (full scan)
	IsCS2(pid int) bool     // cheap check that pid is still a running CS2
	All() (cpu.Mask, error) // every CPU of the system
	Affinity(pid int) (cpu.Mask, error)
	SetAffinity(pid int, m cpu.Mask) error
}

type State int

const (
	Idle  State = iota // CS2 is not running
	OK                 // affinity applied and verified
	Error              // could not apply or verify
)

type Status struct {
	State State
	PIDs  []int
	Mask  cpu.Mask
	Err   error
}

// Enforcer is used by one goroutine at a time.
type Enforcer struct {
	sys System
	// pids caches the CS2 processes found by the last full scan. While they are still
	// alive, each check only re-verifies them instead of listing every process.
	pids []int
}

func New(sys System) *Enforcer { return &Enforcer{sys: sys} }

func (e *Enforcer) find() []int {
	alive := len(e.pids) > 0
	for _, pid := range e.pids {
		alive = alive && e.sys.IsCS2(pid)
	}
	if !alive {
		e.pids = e.sys.Find()
	}
	return e.pids
}

// Check finds CS2, removes the excluded CPUs if needed and verifies the result.
func (e *Enforcer) Check(exclude cpu.Mask) Status {
	pids := e.find()
	if len(pids) == 0 {
		return Status{State: Idle}
	}
	all, err := e.sys.All()
	if err != nil {
		return Status{State: Error, PIDs: pids, Err: err}
	}
	want, err := cpu.Target(all, exclude)
	if err != nil {
		return Status{State: Error, PIDs: pids, Err: err}
	}

	s := Status{State: OK, PIDs: pids}
	for _, pid := range pids {
		cur, err := e.sys.Affinity(pid)
		if err != nil || cur != want {
			if err = e.sys.SetAffinity(pid, want); err == nil {
				cur, err = e.sys.Affinity(pid)
			}
		}
		s.Mask = cur
		switch {
		case err != nil:
			s.State, s.Err = Error, err
		case cur != want:
			s.State, s.Err = Error, ErrRejected
		}
	}
	return s
}
