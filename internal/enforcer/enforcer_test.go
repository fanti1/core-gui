// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package enforcer

import (
	"errors"
	"testing"

	"coregui/internal/cpu"
)

type fakeSystem struct {
	procs  map[int]cpu.Mask
	all    cpu.Mask
	limit  cpu.Mask // CPUs the OS really grants
	setErr error
	scans  int
}

func (f *fakeSystem) Find() (pids []int) {
	f.scans++
	for pid := range f.procs {
		pids = append(pids, pid)
	}
	return pids
}
func (f *fakeSystem) IsCS2(pid int) bool                 { _, ok := f.procs[pid]; return ok }
func (f *fakeSystem) All() (cpu.Mask, error)             { return f.all, nil }
func (f *fakeSystem) Affinity(pid int) (cpu.Mask, error) { return f.procs[pid], nil }
func (f *fakeSystem) SetAffinity(pid int, m cpu.Mask) error {
	if f.setErr == nil {
		f.procs[pid] = m & f.limit
	}
	return f.setErr
}

func TestCheck(t *testing.T) {
	f := &fakeSystem{procs: map[int]cpu.Mask{}, all: 0xFFFF, limit: 0xFFFF}
	e := New(f)
	if s := e.Check(cpu.ExcludeCore0); s.State != Idle {
		t.Fatalf("no CS2: %+v", s)
	}
	f.procs[10] = 0xFFFF
	if s := e.Check(cpu.ExcludeCore0); s.State != OK || s.Mask != 0xFFFE {
		t.Fatalf("CS2 opened: %+v", s)
	}
	scans := f.scans
	if s := e.Check(cpu.ExcludeCore01); s.State != OK || s.Mask != 0xFFFC || f.scans != scans {
		t.Fatalf("option changed: %+v, %d extra scans", s, f.scans-scans)
	}
	f.limit = 0xFF00
	if s := e.Check(cpu.ExcludeCore0); s.State != Error || !errors.Is(s.Err, ErrRejected) {
		t.Fatalf("rejected: %+v", s)
	}
	f.setErr = errors.New("denied")
	if s := e.Check(cpu.ExcludeCore0); s.State != Error || s.Err != f.setErr {
		t.Fatalf("set failed: %+v", s)
	}
	delete(f.procs, 10)
	if s := e.Check(cpu.ExcludeCore0); s.State != Idle {
		t.Fatalf("CS2 closed: %+v", s)
	}
}

func TestNotEnoughCPUs(t *testing.T) {
	e := New(&fakeSystem{procs: map[int]cpu.Mask{1: 0b11}, all: 0b11, limit: 0b11})
	if s := e.Check(cpu.ExcludeCore01); s.State != Error || !errors.Is(s.Err, cpu.ErrNotEnough) {
		t.Errorf("%+v", s)
	}
}
