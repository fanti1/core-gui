// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

const rootSyso = "../../rsrc_windows_amd64.syso"

// The resource object is the only binary in the repository that ends up in the
// executable, so its structure is checked field by field.
func TestSysoStructure(t *testing.T) {
	b, err := os.ReadFile(rootSyso)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if le.Uint16(b) != 0x8664 || le.Uint16(b[2:]) != 1 {
		t.Fatalf("want an amd64 COFF object with one section, got % x", b[:4])
	}
	if name := string(bytes.TrimRight(b[20:28], "\x00")); name != ".rsrc" {
		t.Fatalf("section %q", name)
	}
	size, off := le.Uint32(b[36:]), le.Uint32(b[40:])
	res := readResources(t, b[off:off+size])
	if len(res[rtIcon]) != 9 || len(res[rtGroupIcon]) != 1 || len(res[rtManifest]) != 1 {
		t.Errorf("resources: %d icons, %d groups, %d manifests", len(res[rtIcon]), len(res[rtGroupIcon]), len(res[rtManifest]))
	}
	if len(res[rtManifest]) == 1 && !bytes.Contains(res[rtManifest][0], []byte(`level="asInvoker"`)) {
		t.Error("the manifest must stay asInvoker")
	}
	if len(res[rtVersion]) != 1 || !bytes.Contains(res[rtVersion][0], utf16z("ProductName")) {
		t.Error("VERSIONINFO is missing")
	}
	if relocs := int(le.Uint16(b[52:])); relocs != 9+3 {
		t.Errorf("%d relocations: every data entry needs exactly one", relocs)
	}
}

// The versioned resource is a binary nobody can read in a review, so it must be exactly
// what the generator in this repository makes.
func TestSysoIsReproducible(t *testing.T) {
	want, err := os.ReadFile(rootSyso)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := generate("0.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("rsrc_windows_amd64.syso is not what go generate makes: run it and commit the result")
	}
}

func TestVersion(t *testing.T) {
	syso, _, err := generate("12.34.56-rc1")
	if err != nil {
		t.Fatal(err)
	}
	fixed := []byte{34, 0, 12, 0, 0, 0, 56, 0} // 12.34, 56.0 as two little-endian DWORDs
	for name, want := range map[string][]byte{
		"file version":     utf16z("12.34.56-rc1"),
		"fixed version":    fixed,
		"manifest version": []byte(`name="CoreGUI" version="12.34.56.0"`),
	} {
		if !bytes.Contains(syso, want) {
			t.Errorf("%s not found", name)
		}
	}
	for _, bad := range []string{"", "1", "1.2", "1.2.3.4", "1.2.x", "v1.2.3", "1.2.99999"} {
		if _, err := parseVersion(bad); err == nil {
			t.Errorf("version %q accepted", bad)
		}
	}
}

// readResources walks type -> ID -> language -> data and returns the blobs by type.
func readResources(t *testing.T, sec []byte) map[uint32][][]byte {
	t.Helper()
	le := binary.LittleEndian
	entries := func(dir uint32) (out [][2]uint32) {
		n := uint32(le.Uint16(sec[dir+12:])) + uint32(le.Uint16(sec[dir+14:]))
		for i := range n {
			e := sec[dir+16+8*i:]
			out = append(out, [2]uint32{le.Uint32(e), le.Uint32(e[4:]) &^ 0x80000000})
		}
		return out
	}
	res := map[uint32][][]byte{}
	last := uint32(0)
	for _, typ := range entries(0) {
		if typ[0] <= last {
			t.Errorf("resource types out of order: %d after %d", typ[0], last)
		}
		last = typ[0]
		for _, id := range entries(typ[1]) {
			for _, lang := range entries(id[1]) {
				pos, size := le.Uint32(sec[lang[1]:]), le.Uint32(sec[lang[1]+4:])
				res[typ[0]] = append(res[typ[0]], sec[pos:pos+size])
			}
		}
	}
	return res
}
