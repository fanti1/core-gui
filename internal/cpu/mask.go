// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package cpu has the pure logic about logical CPUs: sets of them, which ones share
// a physical core, and what each mode removes from CS2.
package cpu

import (
	"errors"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

// Mask is a set of logical CPUs: bit N set = CPU N included.
type Mask uint64

// MaxCPUs is how many logical CPUs a Mask can hold.
const MaxCPUs = 64

var (
	ErrNotEnough = errors.New("not enough CPUs")
	// ErrTooMany means a Mask cannot describe this system. Applying a truncated mask
	// would take every CPU from 64 on away from the game, so nothing is applied.
	ErrTooMany = errors.New("more than 64 logical CPUs")
)

// Target returns every system CPU except the excluded ones.
func Target(all, excluded Mask) (Mask, error) {
	want := all &^ excluded
	if want == 0 {
		return 0, ErrNotEnough
	}
	return want, nil
}

// Has reports whether CPU n is in the set.
func (m Mask) Has(n int) bool { return n >= 0 && n < MaxCPUs && m&(1<<n) != 0 }

// Count returns how many CPUs are in the set.
func (m Mask) Count() int { return bits.OnesCount64(uint64(m)) }

// First returns the set with only its lowest CPU.
func (m Mask) First() Mask { return m & -m }

// List returns the CPUs of the set in order.
func (m Mask) List() []int {
	cpus := make([]int, 0, m.Count())
	for ; m != 0; m &= m - 1 {
		cpus = append(cpus, bits.TrailingZeros64(uint64(m)))
	}
	return cpus
}

// String renders a mask as ranges: 0b1111_1110 -> "1-7".
func (m Mask) String() string {
	var parts []string
	cpus := m.List()
	for i := 0; i < len(cpus); {
		j := i
		for j+1 < len(cpus) && cpus[j+1] == cpus[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, strconv.Itoa(cpus[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", cpus[i], cpus[j]))
		}
		i = j + 1
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

// ParseList parses the Linux CPU list format ("0-3,8,10-11") into a mask.
// It returns ErrTooMany instead of dropping CPUs a Mask cannot hold.
func ParseList(s string) (Mask, error) {
	var m Mask
	for _, part := range strings.Split(strings.TrimSpace(s), ",") {
		lo, hi, isRange := strings.Cut(part, "-")
		if !isRange {
			hi = lo
		}
		a, err := strconv.ParseUint(lo, 10, 31)
		if err != nil {
			return 0, err
		}
		b, err := strconv.ParseUint(hi, 10, 31)
		if err != nil {
			return 0, err
		}
		if a > b {
			return 0, fmt.Errorf("invalid CPU range %q", part)
		}
		if b >= MaxCPUs {
			return 0, ErrTooMany
		}
		for i := a; i <= b; i++ {
			m |= 1 << i
		}
	}
	return m, nil
}
