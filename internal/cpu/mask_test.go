// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package cpu

import (
	"errors"
	"slices"
	"testing"
)

func TestTarget(t *testing.T) {
	cases := []struct {
		all, excl, want Mask
		err             error
	}{
		{0xFF, 0b1, 0xFE, nil},
		{0xFFFF, 0b11, 0xFFFC, nil},
		{1<<64 - 1, 0b11, 1<<64 - 4, nil},
		{0b11, 0b11, 0, ErrNotEnough},
		{0b1, 0b1, 0, ErrNotEnough},
	}
	for _, c := range cases {
		if got, err := Target(c.all, c.excl); err != c.err || got != c.want {
			t.Errorf("Target(%#x, %#x) = %#x, %v; want %#x, %v", c.all, c.excl, got, err, c.want, c.err)
		}
	}
}

func TestString(t *testing.T) {
	cases := map[Mask]string{
		0:            "-",
		0b1:          "0",
		0xFFFE:       "1-15",
		0b1011_0110:  "1-2, 4-5, 7",
		1 << 63:      "63",
		1<<64 - 1:    "0-63",
		1<<0 | 1<<8:  "0, 8",
		1<<62 | 0b11: "0-1, 62",
	}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("Mask(%#b).String() = %q; want %q", uint64(in), got, want)
		}
	}
}

func TestParseList(t *testing.T) {
	cases := map[string]Mask{
		"0-15\n":      0xFFFF,
		"0":           0b1,
		"0-3,8,10-11": 0b1101_0000_1111,
		"0-63":        1<<64 - 1,
	}
	for in, want := range cases {
		if got, err := ParseList(in); err != nil || got != want {
			t.Errorf("ParseList(%q) = %#b, %v; want %#b", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "3-1", "-1", "0-", "0,,1", "1-2-3", "0x3"} {
		if got, err := ParseList(in); err == nil {
			t.Errorf("ParseList(%q) = %#b, want an error", in, got)
		}
	}
}

// A2: a list that does not fit must be an error, never a truncated mask.
func TestParseListTooManyCPUs(t *testing.T) {
	for _, in := range []string{"0-127", "64", "0-3,100", "0-2000000000"} {
		if m, err := ParseList(in); !errors.Is(err, ErrTooMany) || m != 0 {
			t.Errorf("ParseList(%q) = %#x, %v; want ErrTooMany", in, m, err)
		}
	}
}

func TestList(t *testing.T) {
	m := Mask(1<<63 | 0b1010)
	if got := m.List(); !slices.Equal(got, []int{1, 3, 63}) || m.Count() != 3 || m.First() != 0b10 {
		t.Errorf("List = %v, Count = %d, First = %#b", got, m.Count(), m.First())
	}
	if !m.Has(63) || m.Has(0) || m.Has(64) || m.Has(-1) {
		t.Error("Has is wrong")
	}
}

// Whatever the input, parsing never panics, and what it accepts survives a round trip.
func FuzzParseList(f *testing.F) {
	for _, s := range []string{"0-15\n", "0-3,8,10-11", "0-127", "63", "5-2", ",", "0-", "99999999999999999999"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		m, err := ParseList(s)
		if err != nil {
			if m != 0 {
				t.Fatalf("error with a non-empty mask %#x", m)
			}
			return
		}
		if m == 0 {
			t.Fatal("accepted a list without CPUs")
		}
		compact := ""
		for _, c := range m.String() {
			if c != ' ' {
				compact += string(c)
			}
		}
		if again, err := ParseList(compact); err != nil || again != m {
			t.Fatalf("%q -> %#x -> %q -> %#x, %v", s, m, compact, again, err)
		}
	})
}
