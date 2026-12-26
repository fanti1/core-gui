// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// CoreGUI removes Core 0 (or Cores 0 and 1) from Counter-Strike 2 automatically.
//
// CS2 keeps every other logical CPU the system has. The app never reads or writes
// process memory: it only finds the process by name and asks the OS to change and
// report its CPU affinity.
//
// Technical details and code layout: docs/TECHNICAL.md.
package main

//go:generate go run ./tools/genicon

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"coregui/internal/app"
	"coregui/internal/autostart"
	"coregui/internal/config"
	"coregui/internal/i18n"
)

var (
	// appVersion is set by the release build: -ldflags "-X main.appVersion=1.2.3".
	appVersion = "dev"

	// appID names the single-instance lock, the window class and the autostart entry.
	// The benchmark builds with another one, to run beside an installed copy.
	appID = "CoreGUI"
)

func main() {
	if !acquireSingleInstance() {
		showExistingInstance()
		return
	}
	a := app.New(system{}, configFile(), appVersion, refreshUI)
	err := runUI(a, !slices.Contains(os.Args[1:], autostart.Minimized))
	if err != nil {
		os.Exit(1)
	}
}

// startApp runs the app loop in the background until a.Close.
func startApp(a *app.App) {
	t := time.NewTicker(app.PollInterval)
	go func() {
		defer t.Stop()
		a.Run(t.C)
	}()
}

func configFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "coregui", "config")
}

// savedLanguage is for messages shown before the app starts.
func savedLanguage() *i18n.Language {
	s, _ := config.Load(configFile())
	return i18n.Resolve(s.Lang, system{}.Languages())
}
