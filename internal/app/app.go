// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package app owns the state of the program. One goroutine (Run) does all the work:
// it checks CS2, applies the changes the user asks for in order, one at a time, and
// publishes immutable snapshots that the window and the tray draw.
package app

import (
	"path/filepath"
	"sync/atomic"
	"time"

	"coregui/internal/autostart"
	"coregui/internal/config"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
	"coregui/internal/logfile"
	"coregui/internal/ui"
)

// PollInterval is how often CS2 is checked.
const PollInterval = 3 * time.Second

// Platform is what the app needs from the OS.
type Platform interface {
	enforcer.System
	Languages() []string // the user's preferred languages, e.g. "pt-BR"
	Autostart() autostart.State
	SetAutostart(on bool) error
}

type App struct {
	sys     Platform
	file    string // settings file, "" if the OS has no place for it
	refresh func()

	cmds chan func()
	quit chan struct{} // closed to stop Run
	done chan struct{} // closed when Run has returned
	snap atomic.Pointer[ui.State]

	// Everything below belongs to Run.
	state ui.State
	enf   *enforcer.Enforcer
	log   *logfile.Log
}

// New loads the settings and publishes the first snapshot. refresh is called, from
// any goroutine, after each new snapshot; it must not block.
func New(sys Platform, file, version string, refresh func()) *App {
	a := &App{
		sys: sys, file: file, refresh: refresh,
		cmds: make(chan func(), 64), quit: make(chan struct{}), done: make(chan struct{}),
	}
	s, err := config.Load(file)
	a.state = ui.State{Settings: s, Version: version, Autostart: sys.Autostart()}
	if err != nil && file != "" {
		a.state.Notice = &ui.Notice{Key: "load_failed", Err: err}
	}
	a.log = logfile.New("", time.Now)
	if file != "" {
		a.log = logfile.New(filepath.Join(filepath.Dir(file), "coregui.log"), time.Now)
	}
	a.log.Enable(s.Log)
	a.log.Printf("start, version %s", version)
	a.logError("settings not read", err)
	a.enf = enforcer.New(sys, s.Mode, time.Now)
	if a.state.Settings.Legacy() {
		exact := a.state.Settings.Migrate(a.enf.Topology())
		a.log.Printf("settings of 1.0.0 became mode %v, same CPUs: %v", a.state.Settings.Mode, exact)
		a.enf.SetMode(a.state.Settings.Mode)
		if a.enf.Topology().All() != 0 { // else try again next time
			a.save()
		}
	}
	a.log.Printf("CPUs %v, %d cores, mode %v", a.enf.Topology().All(), len(a.enf.Topology().Cores), a.state.Settings.Mode)
	a.enf.OnApplying = a.setStatus
	a.state.Lang = i18n.Resolve(a.state.Settings.Lang, sys.Languages())
	a.state.Status = a.enf.Preview()
	a.publish()
	return a
}

// State returns the current snapshot. Safe from any goroutine.
func (a *App) State() *ui.State { return a.snap.Load() }

// Run works until Close. tick triggers the periodic checks.
func (a *App) Run(tick <-chan time.Time) {
	defer close(a.done)
	for {
		a.setStatus(a.enf.Step())
		select {
		case <-a.quit:
			a.enf.Restore() // leave CS2 as it was
			return
		case <-tick:
		case f := <-a.cmds:
			f()
			for len(a.cmds) > 0 { // apply only the last of several quick changes
				(<-a.cmds)()
			}
		}
	}
}

// Close stops Run, which gives CS2 its previous CPUs back, and waits for it, but not forever.
func (a *App) Close(timeout time.Duration) {
	close(a.quit)
	select {
	case <-a.done:
	case <-time.After(timeout):
	}
}

// do queues f for Run.
func (a *App) do(f func()) {
	select {
	case a.cmds <- f:
	case <-a.quit:
	}
}

func (a *App) publish() {
	s := a.state
	s.Events = a.log.Events()
	a.snap.Store(&s)
	a.refresh()
}

func (a *App) setStatus(s enforcer.Status) {
	if !s.Equal(a.state.Status) {
		a.log.Printf("%v, mode %v, target %v, actual %v, %d processes", s.State, s.Mode, s.Target, s.Actual, len(s.PIDs))
		a.logError("cause", s.Err)
		a.state.Status = s
		a.publish()
	}
}

// logError records an error without the paths in it, which contain the user's name.
func (a *App) logError(what string, err error) {
	if err != nil {
		a.log.Printf("%s: %v", what, ui.Cause(err))
	}
}

// notice shows why a request failed, or clears the previous failure of the same kind.
func (a *App) notice(key string, err error) {
	a.logError(key, err)
	if err != nil {
		a.state.Notice = &ui.Notice{Key: key, Err: err}
	} else if n := a.state.Notice; n != nil && n.Key == key {
		a.state.Notice = nil
	}
}

func (a *App) save() {
	a.notice("save_failed", a.state.Settings.Save(a.file))
}

// change edits the settings and saves them.
func (a *App) change(f func(*config.Settings)) {
	a.do(func() {
		f(&a.state.Settings)
		a.save()
		a.publish()
	})
}

// SetMode chooses what to remove from CS2.
func (a *App) SetMode(m cpu.Mode) {
	a.do(func() {
		a.state.Settings.Mode = m
		a.enf.SetMode(m)
		a.state.Status = a.enf.Preview()
		a.save()
		a.publish()
	})
}

func (a *App) ToggleCloseToTray() {
	a.change(func(s *config.Settings) { s.CloseToTray = !s.CloseToTray })
}

// ToggleLog turns the local log file on or off.
func (a *App) ToggleLog() {
	a.change(func(s *config.Settings) {
		s.Log = !s.Log
		a.log.Enable(s.Log)
		a.log.Printf("log file on: %v", s.Log)
	})
}

// TrayHintShown remembers that the "still running" notice was shown, for good.
func (a *App) TrayHintShown() {
	a.change(func(s *config.Settings) { s.TrayHint = true })
}

// Report shows an error that happened outside this package, or clears it (nil).
func (a *App) Report(key string, err error) {
	a.do(func() {
		a.notice(key, err)
		a.publish()
	})
}

// SetLanguage takes "auto" or a language code.
func (a *App) SetLanguage(code string) {
	a.change(func(s *config.Settings) {
		s.Lang = code
		a.state.Lang = i18n.Resolve(code, a.sys.Languages())
	})
}

// ToggleAutostart turns the autostart entry off if it works, and (re)writes it otherwise.
func (a *App) ToggleAutostart() {
	a.do(func() {
		a.notice("autostart_failed", a.sys.SetAutostart(a.sys.Autostart() != autostart.On))
		a.state.Autostart = a.sys.Autostart()
		a.publish()
	})
}

// Refresh reads again what other programs can change. Call it when the UI is shown.
func (a *App) Refresh() {
	a.do(func() {
		if st := a.sys.Autostart(); st != a.state.Autostart {
			a.state.Autostart = st
			a.publish()
		}
	})
}

// TogglePause stops or resumes the changes. It is not saved: a pause ends with the app.
func (a *App) TogglePause() {
	a.do(func() {
		a.enf.SetPaused(a.state.Status.State != enforcer.Paused)
		a.state.Status = a.enf.Preview()
		a.publish()
	})
}

// Retry checks CS2 right now, also during a conflict.
func (a *App) Retry() { a.do(a.enf.Retry) }
