// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package cpu

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/fstest"
)

// smt builds n cores with two threads each. step is the distance between siblings:
// 1 for Windows (0/1), n for most Linux machines (0/n).
func smt(n, step int) Topology {
	var cores []Mask
	for i := range n {
		if step == 1 {
			cores = append(cores, 0b11<<(2*i))
		} else {
			cores = append(cores, 1<<i|1<<(i+step))
		}
	}
	var all Mask
	for _, c := range cores {
		all |= c
	}
	return NewTopology(all, cores)
}

func plain(n int) Topology {
	all := Mask(1<<n - 1)
	if n == 64 {
		all = 1<<64 - 1
	}
	return NewTopology(all, nil)
}

// hybrid is an Intel CPU with 8 P-cores (two threads) and 8 E-cores (one thread).
func hybrid() Topology {
	var cores []Mask
	for i := range 8 {
		cores = append(cores, 0b11<<(2*i))
	}
	return NewTopology(1<<24-1, cores)
}

// A1: "Core 0" is the whole physical core, whatever the numbers of its threads are.
func TestModes(t *testing.T) {
	type opt struct {
		mode    Mode
		cpus    string
		enabled bool
	}
	cases := []struct {
		name string
		topo Topology
		want []opt
	}{
		{"9800X3D on Windows", smt(8, 1), []opt{{CPU0, "0", true}, {Core0, "0-1", true}, {Core01, "0-3", true}}},
		{"9800X3D on Linux", smt(8, 8), []opt{{CPU0, "0", true}, {Core0, "0, 8", true}, {Core01, "0-1, 8-9", true}}},
		{"8 cores without SMT", plain(8), []opt{{Core0, "0", true}, {Core01, "0-1", true}}},
		{"Intel hybrid", hybrid(), []opt{{CPU0, "0", true}, {Core0, "0-1", true}, {Core01, "0-3", true}}},
		{"64 CPUs", smt(32, 1), []opt{{CPU0, "0", true}, {Core0, "0-1", true}, {Core01, "0-3", true}}},
		{"64 cores", plain(64), []opt{{Core0, "0", true}, {Core01, "0-1", true}}},
		{"1 CPU", plain(1), []opt{{Core0, "0", false}}},
		{"2 CPUs", plain(2), []opt{{Core0, "0", true}, {Core01, "0-1", false}}},
		{"1 core with SMT", smt(1, 1), []opt{{CPU0, "0", true}, {Core0, "0-1", false}}},
		{"2 cores with SMT", smt(2, 1), []opt{{CPU0, "0", true}, {Core0, "0-1", true}, {Core01, "0-3", false}}},
		{"unknown", Topology{}, nil},
	}
	for _, c := range cases {
		var got []opt
		for _, o := range c.topo.Options() {
			got = append(got, opt{o.Mode, o.Excluded.String(), o.Enabled})
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestModeFor(t *testing.T) {
	cases := []struct {
		name string
		topo Topology
		want Mode
		ok   bool
	}{
		{"siblings 0/1", smt(8, 1), Core0, true},
		{"no SMT", plain(8), Core01, true},
		{"siblings 0/8", smt(8, 8), Core0, false},
		{"unknown", Topology{}, Core0, false},
	}
	for _, c := range cases {
		if m, ok := c.topo.ModeFor(0b11); m != c.want || ok != c.ok {
			t.Errorf("%s: %v, %v", c.name, m, ok)
		}
	}
}

func TestNewTopology(t *testing.T) {
	// Unordered, duplicated (sysfs lists each core once per thread) and offline CPUs.
	topo := NewTopology(0b1011, []Mask{0b1100, 0b11, 0b11})
	if !slices.Equal(topo.Cores, []Mask{0b11, 0b1000}) || topo.All() != 0b1011 {
		t.Errorf("%b", topo.Cores)
	}
	if !topo.Equal(NewTopology(0b1011, []Mask{0b11})) || topo.Equal(plain(4)) {
		t.Error("Equal is wrong")
	}
}

func TestModeNames(t *testing.T) {
	for _, m := range []Mode{Core0, CPU0, Core01} {
		if got, ok := ParseMode(m.String()); !ok || got != m {
			t.Errorf("%v does not survive a round trip", m)
		}
	}
	if m, ok := ParseMode("nope"); ok || m != Core0 {
		t.Error("unknown modes must be refused")
	}
}

type groupMask struct {
	mask  uint64
	group uint16
}

// record encodes one SYSTEM_LOGICAL_PROCESSOR_INFORMATION_EX.
func record(relationship uint32, groups ...groupMask) []byte {
	le := binary.LittleEndian
	b := le.AppendUint32(nil, relationship)
	b = le.AppendUint32(b, uint32(32+16*len(groups)))
	b = append(b, make([]byte, 22)...)
	b = le.AppendUint16(b, uint16(len(groups)))
	for _, g := range groups {
		b = le.AppendUint64(b, g.mask)
		b = le.AppendUint16(b, g.group)
		b = append(b, make([]byte, 6)...)
	}
	return b
}

func TestParseWindowsCores(t *testing.T) {
	ok := slices.Concat(record(0, groupMask{0b11, 0}), record(3, groupMask{0xFF, 0}), record(0, groupMask{0b1100, 0}))
	if cores, err := ParseWindowsCores(ok); err != nil || !slices.Equal(cores, []Mask{0b11, 0b1100}) {
		t.Errorf("%b, %v", cores, err)
	}
	// A2: a second processor group means more CPUs than a mask can describe.
	two := slices.Concat(record(0, groupMask{0b11, 0}), record(0, groupMask{0b11, 1}))
	if _, err := ParseWindowsCores(two); !errors.Is(err, ErrTooMany) {
		t.Errorf("two groups: %v", err)
	}
	if _, err := ParseWindowsCores(record(0, groupMask{1, 0}, groupMask{1, 1})); !errors.Is(err, ErrTooMany) {
		t.Errorf("core in two groups: %v", err)
	}
	for name, b := range map[string][]byte{
		"empty": nil, "short": ok[:20], "truncated": ok[:40], "no cores": record(3, groupMask{1, 0}), "no groups": record(0),
	} {
		if cores, err := ParseWindowsCores(b); err == nil {
			t.Errorf("%s: accepted as %b", name, cores)
		}
	}
}

func sysfs(online string, siblings func(cpu int) string, n int) fstest.MapFS {
	dir := fstest.MapFS{"online": {Data: []byte(online + "\n")}}
	for i := range n {
		if s := siblings(i); s != "" {
			dir[fmt.Sprintf("cpu%d/topology/thread_siblings_list", i)] = &fstest.MapFile{Data: []byte(s + "\n")}
		}
	}
	return dir
}

func TestReadSysfs(t *testing.T) {
	topo, err := ReadSysfs(sysfs("0-15", func(i int) string { return fmt.Sprintf("%d,%d", i%8, i%8+8) }, 16))
	if err != nil || !topo.Equal(smt(8, 8)) {
		t.Errorf("siblings 0/8: %v, %v", topo, err)
	}
	topo, err = ReadSysfs(sysfs("0-3", func(int) string { return "" }, 4))
	if err != nil || !topo.Equal(plain(4)) {
		t.Errorf("no topology files: %v, %v", topo, err)
	}
	if _, err = ReadSysfs(sysfs("0-127", func(int) string { return "" }, 0)); !errors.Is(err, ErrTooMany) {
		t.Errorf("128 CPUs: %v", err)
	}
	if _, err = ReadSysfs(sysfs("0-1", func(int) string { return "?" }, 2)); err == nil {
		t.Error("garbage siblings accepted")
	}
	if _, err = ReadSysfs(fstest.MapFS{}); err == nil {
		t.Error("missing files accepted")
	}
}
