// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package ui turns the app state into texts and into a list of things to draw. It is
// pure: no OS calls, no globals. The window and the tray only render its output.
package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"coregui/internal/autostart"
	"coregui/internal/config"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
)

const (
	AppName = "CoreGUI"
	Credit  = "fanti1"
)

// Notice tells the user that something they asked for did not work. Key is a text
// with one %s for the cause.
type Notice struct {
	Key string
	Err error
}

// State is an immutable snapshot of everything the interface shows.
type State struct {
	Status    enforcer.Status
	Settings  config.Settings
	Autostart autostart.State
	Lang      *i18n.Language
	Version   string
	Notice    *Notice
	Events    []string // the latest log entries, for the diagnostics
}

// StatusLines returns the title of the current state and its explanation.
func (s *State) StatusLines() (title, detail string) {
	st, l := s.Status, s.Lang
	switch st.State {
	case enforcer.Applying:
		return l.T("applying"), l.Tf("applying_text", st.Target)
	case enforcer.Verified:
		return l.Tf("verified", s.ModeName(st.Mode)), l.Tf("verified_text", st.Actual, joinInts(st.PIDs))
	case enforcer.Paused:
		return l.T("paused"), l.T("paused_text")
	case enforcer.Conflict:
		return l.T("conflict"), l.T("conflict_text")
	case enforcer.NoPermission:
		return l.T("denied"), l.T("denied_text")
	case enforcer.Unsupported:
		return l.T("unsupported"), l.T("unsupported_text")
	case enforcer.Failed:
		return l.T("failed"), l.Tf("error", s.errText(st.Err))
	}
	if st.Target == 0 {
		return l.T("waiting"), l.Tf("error", l.T("not_enough"))
	}
	return l.T("waiting"), l.Tf("planned", st.Target, st.Topology.All())
}

// Symbol marks a state where color alone or no color is available.
func Symbol(s enforcer.State) string {
	switch s {
	case enforcer.Idle, enforcer.Applying:
		return "…"
	case enforcer.Verified:
		return "✔"
	case enforcer.Paused:
		return "‖"
	}
	return "✖"
}

func (s *State) Tooltip() string {
	title, _ := s.StatusLines()
	return AppName + " — " + title
}

// NoticeText returns the current notice, or "".
func (s *State) NoticeText() string {
	if s.Notice == nil {
		return ""
	}
	return s.Lang.Tf(s.Notice.Key, s.errText(s.Notice.Err))
}

// ModeName names a mode: "Core 0".
func (s *State) ModeName(m cpu.Mode) string {
	switch m {
	case cpu.CPU0:
		return "CPU 0"
	case cpu.Core01:
		return s.Lang.T("core01")
	}
	return s.Lang.T("core0")
}

// OptionName names an option with the CPUs it removes: "Core 0 (CPU 0-1)".
func (s *State) OptionName(o cpu.Option) string {
	return s.ModeName(o.Mode) + " (" + s.OptionDetail(o) + ")"
}

// OptionDetail tells what an option removes: "CPU 0-1".
func (s *State) OptionDetail(o cpu.Option) string {
	if o.Mode == cpu.CPU0 {
		return s.Lang.T("one_thread")
	}
	return "CPU " + o.Excluded.String()
}

// Selected reports whether an option is the one in use. Two modes that remove the
// same CPUs are the same option.
func (s *State) Selected(o cpu.Option) bool {
	return o.Excluded == s.Status.Topology.Excluded(s.Settings.Mode)
}

// PauseLabel names the button that pauses or resumes.
func (s *State) PauseLabel() string {
	if s.Status.State == enforcer.Paused {
		return s.Lang.T("resume")
	}
	return s.Lang.T("pause")
}

// CanRetry reports whether checking again right now makes sense to offer.
func (s *State) CanRetry() bool {
	switch s.Status.State {
	case enforcer.Conflict, enforcer.NoPermission, enforcer.Failed:
		return true
	}
	return false
}

// AutostartHint explains an autostart entry that does not work ("" if all is well).
func (s *State) AutostartHint() string {
	switch s.Autostart {
	case autostart.Moved:
		return s.Lang.T("autostart_moved")
	case autostart.Disabled:
		return s.Lang.T("autostart_disabled")
	}
	return ""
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
	return Cause(err).Error() // OS errors are already localized by the OS
}

// Cause strips file paths from an error: they are long, and they contain the user's
// name, which must not end up in a log or in a bug report.
func Cause(err error) error {
	var pe *fs.PathError
	var le *os.LinkError
	var se *os.SyscallError
	var en syscall.Errno
	switch {
	case errors.As(err, &en):
		return en
	case errors.As(err, &pe):
		return pe.Err
	case errors.As(err, &le):
		return le.Err
	case errors.As(err, &se):
		return se.Err
	}
	return err
}

// LanguageLabel names the language in use: "Automatic (English)".
func (s *State) LanguageLabel() string {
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
