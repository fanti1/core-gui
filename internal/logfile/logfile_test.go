// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func clock() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

func TestOffByDefault(t *testing.T) {
	file := filepath.Join(t.TempDir(), "log")
	l := New(file, clock)
	for i := range 100 {
		l.Printf("event %d", i)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the file must not exist until the user asks for it")
	}
	if e := l.Events(); len(e) != maxEvents || e[len(e)-1] != "2026-01-02 03:04:05 event 99" {
		t.Errorf("%d events, last %q", len(e), e[len(e)-1])
	}
}

func TestSizeIsLimited(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "log")
	l := New(file, clock)
	l.Enable(true)
	line := strings.Repeat("x", 16<<10)
	for range 3 * maxSize / len(line) {
		l.Printf("%s", line)
	}
	files, _ := filepath.Glob(file + "*")
	if len(files) != 2 {
		t.Fatalf("files: %v", files)
	}
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil || fi.Size() > maxSize {
			t.Errorf("%s: %d bytes, %v", f, fi.Size(), err)
		}
	}
	l.Enable(false)
	before, _ := os.ReadFile(file)
	l.Printf("not written")
	if after, _ := os.ReadFile(file); len(after) != len(before) {
		t.Error("written while off")
	}
}

func TestUnwritableFileIsHarmless(t *testing.T) {
	l := New(t.TempDir(), clock) // a directory
	l.Enable(true)
	l.Printf("x")
	if len(l.Events()) != 1 {
		t.Error("the event must stay in memory")
	}
}
