// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package cpu has the pure logic about logical CPUs: sets of them and their text form.
package cpu

import (
	"errors"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

// Mask is a set of logical CPUs: bit N set = CPU N included.
// Systems with more than 64 logical CPUs are limited to the first 64.
type Mask uint64

const (
	ExcludeCore0  Mask = 0b01 // remove CPU 0
	ExcludeCore01 Mask = 0b11 // remove CPUs 0 and 1
)

var ErrNotEnough = errors.New("not enough CPUs")

// Target returns every system CPU except the excluded ones.
func Target(all, excluded Mask) (Mask, error) {
	want := all &^ excluded
	if want == 0 {
		return 0, ErrNotEnough
	}
	return want, nil
}

// String renders a mask as ranges: 0b1111_1110 -> "1-7".
func (m Mask) String() string {
	var parts []string
	for i := 0; i < 64; {
		if m&(1<<i) == 0 {
			i++
			continue
		}
		j := i
		for j+1 < 64 && m&(1<<(j+1)) != 0 {
			j++
		}
		if i == j {
			parts = append(parts, strconv.Itoa(i))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", i, j))
		}
		i = j + 1
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

// ParseList parses the Linux CPU list format ("0-3,8,10-11") into a mask.
func ParseList(s string) (Mask, error) {
	var m Mask
	for _, part := range strings.Split(strings.TrimSpace(s), ",") {
		lo, hi, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(lo)
		if err != nil {
			return 0, err
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(hi); err != nil {
				return 0, err
			}
		}
		for i := a; i <= b && i < 64; i++ {
			m |= 1 << i
		}
	}
	return m, nil
}

// Has reports whether CPU n is in the set.
func (m Mask) Has(n int) bool { return n >= 0 && n < 64 && m&(1<<n) != 0 }

// List returns the CPUs of the set in order.
func (m Mask) List() []int {
	cpus := make([]int, 0, bits.OnesCount64(uint64(m)))
	for ; m != 0; m &= m - 1 {
		cpus = append(cpus, bits.TrailingZeros64(uint64(m)))
	}
	return cpus
}
