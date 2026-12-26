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
	"slices"
)

// minimizedArg is used by autostart: start in the tray, window hidden.
const minimizedArg = "--minimized"

var (
	// appVersion is set by the release build: -ldflags "-X main.appVersion=1.2.3".
	appVersion = "dev"

	// appID names the single-instance lock, the window class and the autostart entry.
	// The benchmark builds with another one, to run beside an installed copy.
	appID = "CoreGUI"
)

func main() {
	if !acquireSingleInstance() {
		showExistingInstance() // bring the running instance's window to front
		return
	}
	loadSettings()
	runUI(!slices.Contains(os.Args[1:], minimizedArg))
}
