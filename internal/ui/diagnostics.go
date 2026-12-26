// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package ui

import (
	"fmt"
	"strings"

	"coregui/internal/autostart"
)

// Diagnostics is what "Copy diagnostics" copies, to paste into a bug report. It is
// always in English and has no user name, path, computer name or process list.
func (s *State) Diagnostics(system string) string {
	st := s.Status
	cores := make([]string, len(st.Topology.Cores))
	for i, c := range st.Topology.Cores {
		cores[i] = c.String()
	}
	last := "none"
	if st.Err != nil {
		last = Cause(st.Err).Error()
	}
	if s.Notice != nil {
		last += "; " + s.Notice.Key + ": " + Cause(s.Notice.Err).Error()
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("%s %s", AppName, s.Version)
	line("System: %s", system)
	line("CPUs: %v (%d logical, %d physical cores)", st.Topology.All(), st.Topology.All().Count(), len(cores))
	line("Cores: %s", strings.Join(cores, " | "))
	line("Mode: %v, removes CPU %v, target CPU %v", s.Settings.Mode, st.Excluded, st.Target)
	line("State: %v (mode %v), %d CS2 processes, affinity CPU %v", st.State, st.Mode, len(st.PIDs), st.Actual)
	line("Last error: %s", last)
	line("Autostart: %s, close to tray: %v, language: %s (%s), log file: %v",
		map[autostart.State]string{autostart.Off: "off", autostart.On: "on", autostart.Moved: "other path", autostart.Disabled: "disabled by the system"}[s.Autostart],
		s.Settings.CloseToTray, s.Settings.Lang, s.Lang.Code, s.Settings.Log)
	line("Events:")
	for _, e := range s.Events {
		line("  %s", e)
	}
	return b.String()
}
