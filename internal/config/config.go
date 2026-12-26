// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package config reads and writes the settings file, a list of key=value lines:
//
//	version=2                 file format
//	mode=core0|cpu0|core01    what to remove from CS2
//	close_to_tray=1|0         window close button hides to tray
//	lang=auto|en|pt...        interface language
//	log=0|1                   keep a local log
//	tray_hint=0|1             the "still running in the tray" notice was shown
//
// CoreGUI 1.0.0 wrote exclude=0|01 instead of version and mode: the logical CPU 0, or
// the logical CPUs 0 and 1. Migrate turns it into the mode with the same effect.
//
// The file is untrusted input: unknown lines are kept but ignored, and invalid values
// fall back to the default of that setting.
package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"coregui/internal/cpu"
)

const (
	version  = 2
	maxSize  = 64 << 10 // larger files are not settings
	maxExtra = 32       // unknown lines kept when saving
)

// Settings is everything the user can configure.
type Settings struct {
	Mode        cpu.Mode
	CloseToTray bool
	Lang        string // "auto" or a language code
	Log         bool
	TrayHint    bool // already shown

	legacy  string   // exclude= value of a 1.0.0 file that still needs Migrate
	version int      // of the file, if newer than this program
	extra   []string // lines this version does not know, kept for newer ones
}

// Default returns the settings of a new installation.
func Default() Settings {
	return Settings{Mode: cpu.Core0, CloseToTray: true, Lang: "auto", version: version}
}

// Parse reads the content of a settings file.
func Parse(b []byte) Settings {
	s := Default()
	hasMode := false
	flag := func(dst *bool, v string) {
		if v == "0" || v == "1" {
			*dst = v == "1"
		}
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch {
		case line == "":
		case ok && k == "version":
			if n, err := strconv.Atoi(v); err == nil && n > version {
				s.version = n
			}
		case ok && k == "mode":
			if m, valid := cpu.ParseMode(v); valid {
				s.Mode, hasMode = m, true
			}
		case ok && k == "exclude":
			if v == "0" || v == "01" {
				s.legacy = v
			}
		case ok && k == "close_to_tray":
			flag(&s.CloseToTray, v)
		case ok && k == "lang":
			if validLang(v) {
				s.Lang = v
			}
		case ok && k == "log":
			flag(&s.Log, v)
		case ok && k == "tray_hint":
			flag(&s.TrayHint, v)
		case len(s.extra) < maxExtra:
			s.extra = append(s.extra, line)
		}
	}
	if hasMode {
		s.legacy = ""
	}
	return s
}

func validLang(v string) bool {
	if v == "" || len(v) > 8 {
		return false
	}
	for _, c := range v {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// Legacy reports whether the settings came from 1.0.0 and need Migrate.
func (s *Settings) Legacy() bool { return s.legacy != "" }

// Migrate picks the mode that removes the same CPUs as the 1.0.0 setting did on this
// machine. exact is false if no mode does; then the closest one is used.
func (s *Settings) Migrate(t cpu.Topology) (exact bool) {
	old := s.legacy
	s.legacy = ""
	switch old {
	case "0":
		s.Mode, exact = cpu.CPU0, true
	case "01":
		if s.Mode, exact = t.ModeFor(0b11); !exact {
			s.Mode = cpu.Core01
		}
	default:
		exact = true
	}
	return exact
}

// Format renders the settings file.
func (s Settings) Format() []byte {
	bit := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	b := fmt.Appendf(nil, "version=%d\nmode=%s\nclose_to_tray=%d\nlang=%s\nlog=%d\ntray_hint=%d\n",
		max(s.version, version), s.Mode, bit(s.CloseToTray), s.Lang, bit(s.Log), bit(s.TrayHint))
	for _, line := range s.extra {
		b = append(append(b, line...), '\n')
	}
	return b
}

// Load reads a settings file. A missing file is a new installation, not an error.
// After any other error the settings are the default ones.
func Load(file string) (Settings, error) {
	f, err := os.Open(file)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err == nil && len(b) > maxSize {
		err = errors.New("settings file too large")
	}
	if err != nil {
		return Default(), err
	}
	return Parse(b), nil
}

// Save replaces the settings file atomically: a crash or a full disk leaves the old
// file, never half of a new one.
func (s Settings) Save(file string) (err error) {
	if file == "" {
		return errors.New("no settings folder")
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	_, err = tmp.Write(s.Format())
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
