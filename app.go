// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"coregui/internal/config"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
	"coregui/internal/ui"
)

const pollInterval = 3 * time.Second

var (
	settings   atomic.Pointer[config.Settings]
	lang       atomic.Pointer[i18n.Language]
	lastStatus atomic.Pointer[enforcer.Status]
	kick       = make(chan struct{}, 1) // triggers an immediate check
)

func configFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "coregui", "config")
}

func loadSettings() {
	b, _ := os.ReadFile(configFile())
	s := config.Parse(b)
	settings.Store(&s)
	lang.Store(i18n.Resolve(s.Lang, systemLanguages()))
}

// change applies f to a copy of the settings, saves and refreshes every UI.
func change(f func(*config.Settings)) {
	s := *settings.Load()
	f(&s)
	settings.Store(&s)
	lang.Store(i18n.Resolve(s.Lang, systemLanguages()))
	if f := configFile(); f != "" {
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		_ = os.WriteFile(f, s.Format(), 0o644)
	}
	refreshUI()
}

func setExclude(m cpu.Mask) {
	change(func(s *config.Settings) { s.Exclude = m })
	select {
	case kick <- struct{}{}:
	default:
	}
}

func toggleCloseToTray() { change(func(s *config.Settings) { s.CloseToTray = !s.CloseToTray }) }

func setLanguage(code string) { change(func(s *config.Settings) { s.Lang = code }) }

func toggleAutostart(on bool) {
	_ = setAutostart(on)
	refreshUI() // shows the real state even if it failed
}

// uiState collects everything the interface shows.
func uiState() *ui.State {
	st := &ui.State{
		Settings:  *settings.Load(),
		Autostart: autostartEnabled(),
		Lang:      lang.Load(),
		Version:   appVersion,
	}
	st.System, _ = system{}.All()
	if s := lastStatus.Load(); s != nil {
		st.Status = *s
	}
	return st
}

// run checks CS2 every pollInterval (or when kicked) and refreshes the UI when the status changes.
func run() {
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	e := enforcer.New(system{})
	last := ""
	for {
		ex := settings.Load().Exclude
		s := e.Check(ex)
		if key := fmt.Sprint(s, ex); key != last {
			lastStatus.Store(&s)
			refreshUI()
			last = key
		}
		select {
		case <-t.C:
		case <-kick:
		}
	}
}
