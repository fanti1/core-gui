// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package config reads and writes the settings file, a list of key=value lines:
//
//	exclude=0|01        cores removed from CS2
//	close_to_tray=1|0   window close button hides to tray
//	lang=auto|en|pt...  interface language
package config

import (
	"fmt"
	"strings"

	"coregui/internal/cpu"
)

// Settings is everything the user can configure.
type Settings struct {
	Exclude     cpu.Mask // CPUs CS2 must NOT use (cpu.ExcludeCore0 / cpu.ExcludeCore01)
	CloseToTray bool
	Lang        string // "auto" or a language code
}

// Default returns the settings of a new installation.
func Default() Settings {
	return Settings{Exclude: cpu.ExcludeCore0, CloseToTray: true, Lang: "auto"}
}

// Parse reads a settings file. Unknown lines are ignored.
func Parse(b []byte) Settings {
	s := Default()
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "exclude":
			if v == "01" {
				s.Exclude = cpu.ExcludeCore01
			}
		case "close_to_tray":
			s.CloseToTray = v != "0"
		case "lang":
			s.Lang = v
		}
	}
	return s
}

// Format renders the settings file.
func (s Settings) Format() []byte {
	ex, ct := "0", "1"
	if s.Exclude == cpu.ExcludeCore01 {
		ex = "01"
	}
	if !s.CloseToTray {
		ct = "0"
	}
	return fmt.Appendf(nil, "exclude=%s\nclose_to_tray=%s\nlang=%s\n", ex, ct, s.Lang)
}
