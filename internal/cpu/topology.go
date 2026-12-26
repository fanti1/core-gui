// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package cpu

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

// Topology tells which logical CPUs (threads) belong to the same physical core.
type Topology struct {
	// Cores has one set per physical core, ordered by its lowest CPU: Cores[0] is
	// "Core 0", the one that contains the first CPU.
	Cores []Mask
}

// NewTopology groups the CPUs in all by physical core. CPUs that no core mentions
// count as a core of their own.
func NewTopology(all Mask, cores []Mask) Topology {
	var t Topology
	for _, c := range cores {
		if c &= all; c != 0 {
			t.Cores = append(t.Cores, c)
			all &^= c
		}
	}
	for ; all != 0; all &= all - 1 {
		t.Cores = append(t.Cores, all.First())
	}
	slices.SortFunc(t.Cores, func(a, b Mask) int {
		if a.First() < b.First() {
			return -1
		}
		return 1
	})
	return t
}

// All returns every logical CPU.
func (t Topology) All() Mask {
	var m Mask
	for _, c := range t.Cores {
		m |= c
	}
	return m
}

func (t Topology) Equal(o Topology) bool { return slices.Equal(t.Cores, o.Cores) }

// Mode is what to remove from CS2.
type Mode int

const (
	Core0  Mode = iota // physical core 0 with all its threads
	CPU0               // only logical CPU 0
	Core01             // physical cores 0 and 1 with all their threads
)

var modeNames = map[Mode]string{Core0: "core0", CPU0: "cpu0", Core01: "core01"}

func (m Mode) String() string { return modeNames[m] }

// ParseMode is the inverse of Mode.String.
func ParseMode(s string) (Mode, bool) {
	for m, name := range modeNames {
		if name == s {
			return m, true
		}
	}
	return Core0, false
}

// Excluded returns the CPUs that a mode removes on this machine.
func (t Topology) Excluded(m Mode) Mask {
	switch {
	case len(t.Cores) == 0:
		return 0
	case m == CPU0:
		return t.Cores[0].First()
	case m == Core01 && len(t.Cores) > 1:
		return t.Cores[0] | t.Cores[1]
	}
	return t.Cores[0]
}

// Option is one choice offered on this machine.
type Option struct {
	Mode     Mode
	Excluded Mask
	Enabled  bool // false if it would leave no CPU to CS2
}

// Options lists the modes that make a difference on this machine: when two of them
// remove the same CPUs only one is listed (Core0 before the others).
func (t Topology) Options() []Option {
	var out []Option
	for _, m := range []Mode{CPU0, Core0, Core01} {
		ex := t.Excluded(m)
		if ex == 0 || m != Core0 && ex == t.Excluded(Core0) {
			continue
		}
		_, err := Target(t.All(), ex)
		out = append(out, Option{m, ex, err == nil})
	}
	return out
}

// ModeFor finds the mode that removes exactly these CPUs.
func (t Topology) ModeFor(excluded Mask) (Mode, bool) {
	for _, m := range []Mode{Core0, Core01, CPU0} {
		if excluded != 0 && t.Excluded(m) == excluded {
			return m, true
		}
	}
	return Core0, false
}

// ParseWindowsCores parses the buffer GetLogicalProcessorInformationEx fills for
// RelationProcessorCore on a 64-bit system: a list of
//
//	SYSTEM_LOGICAL_PROCESSOR_INFORMATION_EX { DWORD Relationship, Size; PROCESSOR_RELATIONSHIP }
//	PROCESSOR_RELATIONSHIP { BYTE Flags, EfficiencyClass, Reserved[20]; WORD GroupCount; GROUP_AFFINITY[] }
//	GROUP_AFFINITY { KAFFINITY Mask; WORD Group, Reserved[3] }
//
// It returns ErrTooMany if the CPUs are spread over several processor groups.
func ParseWindowsCores(b []byte) ([]Mask, error) {
	errBad := errors.New("invalid processor information")
	le := binary.LittleEndian
	var cores []Mask
	for len(b) > 0 {
		if len(b) < 32 {
			return nil, errBad
		}
		size := le.Uint32(b[4:])
		if size < 32 || uint64(size) > uint64(len(b)) {
			return nil, errBad
		}
		if le.Uint32(b) == 0 { // RelationProcessorCore
			groups := int(le.Uint16(b[30:]))
			if groups == 0 || 32+16*groups > int(size) {
				return nil, errBad
			}
			if groups > 1 || le.Uint16(b[40:]) != 0 {
				return nil, ErrTooMany
			}
			cores = append(cores, Mask(le.Uint64(b[32:])))
		}
		b = b[size:]
	}
	if len(cores) == 0 {
		return nil, errBad
	}
	return cores, nil
}

// ReadSysfs reads the topology from Linux's /sys/devices/system/cpu. A missing
// thread_siblings_list (some virtual machines) means a core with a single thread.
func ReadSysfs(dir fs.FS) (Topology, error) {
	b, err := fs.ReadFile(dir, "online")
	if err != nil {
		return Topology{}, err
	}
	all, err := ParseList(string(b))
	if err != nil {
		return Topology{}, err
	}
	var cores []Mask
	for _, n := range all.List() {
		b, err := fs.ReadFile(dir, "cpu"+strconv.Itoa(n)+"/topology/thread_siblings_list")
		if err != nil {
			continue
		}
		c, err := ParseList(strings.TrimSpace(string(b)))
		if err != nil {
			return Topology{}, err
		}
		cores = append(cores, c)
	}
	return NewTopology(all, cores), nil
}
