// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package ui turns the app state into texts and into a list of things to draw. It is
// pure: no OS calls, no globals. The window and the tray only render its output.
package ui

import (
	"errors"
	"fmt"
	"strings"

	"coregui/internal/config"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
)

const (
	AppName = "CoreGUI"
	Credit  = "fanti1"
)

// State is everything the interface shows.
type State struct {
	Status    enforcer.Status
	Settings  config.Settings
	System    cpu.Mask // every CPU of the system, 0 if unknown
	Autostart bool
	Lang      *i18n.Language
	Version   string
}

// StatusLines returns the main status line and the detail line.
func (s *State) StatusLines() (main, detail string) {
	st, l := s.Status, s.Lang
	switch st.State {
	case enforcer.OK:
		return l.Tf("running_ok", s.excludedName(), joinInts(st.PIDs)), l.Tf("verified", st.Mask)
	case enforcer.Error:
		return l.Tf("running_err", joinInts(st.PIDs)), l.Tf("error", s.errText(st.Err))
	}
	return l.T("waiting"), s.planned()
}

func (s *State) Tooltip() string {
	l := s.Lang
	switch s.Status.State {
	case enforcer.OK:
		return AppName + " — " + l.Tf("tip_ok", s.excludedName())
	case enforcer.Error:
		return AppName + " — " + l.Tf("tip_err", s.errText(s.Status.Err))
	}
	return AppName + " — " + l.T("tip_wait")
}

// planned describes what applies on this machine, e.g. "CS2 will use: CPU 1-15 (of 0-15)".
func (s *State) planned() string {
	if s.System == 0 {
		return s.Lang.T("cpus_unknown")
	}
	want, err := cpu.Target(s.System, s.Settings.Exclude)
	if err != nil {
		return s.Lang.Tf("error", s.errText(err))
	}
	return s.Lang.Tf("planned", want, s.System)
}

func (s *State) excludedName() string {
	if s.Settings.Exclude == cpu.ExcludeCore01 {
		return s.Lang.T("core01")
	}
	return s.Lang.T("core0")
}

func (s *State) errText(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, cpu.ErrNotEnough):
		return s.Lang.T("not_enough")
	case errors.Is(err, enforcer.ErrRejected):
		return s.Lang.T("rejected")
	}
	return err.Error() // OS errors are already localized by the OS
}

func (s *State) languageLabel() string {
	if s.Settings.Lang == i18n.Auto {
		return s.Lang.T("auto") + " (" + s.Lang.Name + ")"
	}
	return s.Lang.Name
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = fmt.Sprint(n)
	}
	return strings.Join(s, ", ")
}
