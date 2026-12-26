// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package logfile keeps the latest events in memory and, only if the user turned it on,
// in a local file with a limited size. Nothing is ever sent anywhere.
package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	maxSize   = 256 << 10 // then the file becomes .old, replacing the previous one
	maxEvents = 30        // kept in memory for the diagnostics
)

// Log is used by one goroutine at a time.
type Log struct {
	file   string
	on     bool
	now    func() time.Time
	events []string
}

// New returns a log that only remembers. file is where Enable(true) starts writing.
func New(file string, now func() time.Time) *Log { return &Log{file: file, now: now} }

// Enable turns the file on or off.
func (l *Log) Enable(on bool) { l.on = on }

// Printf records an event. Callers must leave out paths and names of the user. A log
// that cannot be written is not worth an error message: the event stays in memory.
func (l *Log) Printf(format string, args ...any) {
	line := l.now().Format("2006-01-02 15:04:05 ") + fmt.Sprintf(format, args...)
	if l.events = append(l.events, line); len(l.events) > maxEvents {
		l.events = append(l.events[:0:0], l.events[1:]...)
	}
	if l.on && l.file != "" {
		_ = l.write(line + "\n")
	}
}

func (l *Log) write(line string) error {
	if fi, err := os.Stat(l.file); err == nil && fi.Size()+int64(len(line)) > maxSize {
		if err := os.Rename(l.file, l.file+".old"); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(l.file), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(l.file, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Events returns the latest events, oldest first.
func (l *Log) Events() []string { return append([]string(nil), l.events...) }
