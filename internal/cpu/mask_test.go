// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package cpu

import (
	"slices"
	"testing"
)

func TestTargetMask(t *testing.T) {
	cases := []struct {
		all, excl, want Mask
		fails           bool
	}{
		{0xFF, ExcludeCore0, 0xFE, false},     // 8 threads  -> 1-7
		{0xFF, ExcludeCore01, 0xFC, false},    // 8 threads  -> 2-7
		{0xFFFF, ExcludeCore0, 0xFFFE, false}, // 16 threads -> 1-15
		{0b11, ExcludeCore01, 0, true},        // 2 threads, nothing left
		{0b1, ExcludeCore0, 0, true},          // 1 thread, nothing left
	}
	for _, c := range cases {
		got, err := Target(c.all, c.excl)
		if (err != nil) != c.fails || got != c.want {
			t.Errorf("Target(%#x, %#x) = %#x, %v; want %#x, fails=%v", c.all, c.excl, got, err, c.want, c.fails)
		}
	}
}

func TestString(t *testing.T) {
	cases := map[Mask]string{
		0:           "-",
		0b1:         "0",
		0xFFFE:      "1-15",
		0b1011_0110: "1-2, 4-5, 7",
		1 << 63:     "63",
	}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("Mask(%#b).String() = %q; want %q", in, got, want)
		}
	}
}

func TestParseList(t *testing.T) {
	cases := map[string]Mask{
		"0-15\n":      0xFFFF,
		"0":           0b1,
		"0-3,8,10-11": 0b1101_0000_1111,
	}
	for in, want := range cases {
		if got, err := ParseList(in); err != nil || got != want {
			t.Errorf("ParseList(%q) = %#b, %v; want %#b", in, got, err, want)
		}
	}
	if _, err := ParseList("abc"); err == nil {
		t.Error("ParseList(\"abc\") should fail")
	}
}

func TestParseListTruncatesAt64(t *testing.T) {
	// Known problem A2: CPUs from 64 on silently disappear.
	if m, err := ParseList("0-127"); err != nil || m != 1<<64-1 {
		t.Errorf("%#x, %v", m, err)
	}
}

func TestList(t *testing.T) {
	m := Mask(1<<63 | 0b1010)
	if got := m.List(); !slices.Equal(got, []int{1, 3, 63}) {
		t.Errorf("List = %v", got)
	}
	if !m.Has(63) || m.Has(0) || m.Has(64) || m.Has(-1) {
		t.Error("Has is wrong")
	}
}
