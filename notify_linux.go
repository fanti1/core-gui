// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"coregui/internal/ui"
	"github.com/godbus/dbus/v5"
)

// hasTray reports whether the desktop can show tray icons at all. If the session bus
// cannot be asked, it answers yes, so nobody is alarmed without a reason.
func hasTray() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var owned bool
	err = conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0,
		"org.kde.StatusNotifierWatcher").Store(&owned)
	return err != nil || owned
}

// notify shows a desktop notification through the session bus, and prints the text
// for those who started the app from a terminal.
func notify(text string) {
	fmt.Fprintln(os.Stderr, ui.AppName+": "+text)
	conn, err := dbus.SessionBus()
	if err != nil {
		return // no desktop session: the terminal is all there is
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").CallWithContext(ctx,
		"org.freedesktop.Notifications.Notify", 0,
		ui.AppName, uint32(0), "", ui.AppName, text, []string{}, map[string]dbus.Variant{}, int32(-1))
}
