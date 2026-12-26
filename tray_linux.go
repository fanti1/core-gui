// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

// Linux UI: tray icon and menu only (StatusNotifierItem via fyne.io/systray).
// There is no settings window, which keeps the app free of GTK/Qt; the menu has
// every option, including the language submenu.

import (
	"sync"
	"sync/atomic"

	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
	"fyne.io/systray"
)

var trayUI atomic.Pointer[tray]

type tray struct {
	mu                 sync.Mutex
	icons              iconSet
	lastIcon           enforcer.State
	status, detail     *systray.MenuItem
	rm0, rm01          *systray.MenuItem
	autostart, exit    *systray.MenuItem
	langMenu, langAuto *systray.MenuItem
	langItems          []*systray.MenuItem // one per language
}

// runUI runs the tray until the user exits. Linux has no window, so show is ignored.
func runUI(show bool) { systray.Run(onReady, nil) }

// refreshUI redraws the tray from the current state. Safe from any goroutine.
func refreshUI() {
	if t := trayUI.Load(); t != nil {
		t.refresh()
	}
}

func showExistingInstance() {}

func onReady() {
	t := &tray{icons: makeIcons(), lastIcon: -1}

	t.status = systray.AddMenuItem("", "")
	t.status.Disable()
	t.detail = systray.AddMenuItem("", "")
	t.detail.Disable()
	systray.AddSeparator()
	t.rm0 = systray.AddMenuItemCheckbox("", "", false)
	t.rm01 = systray.AddMenuItemCheckbox("", "", false)
	systray.AddSeparator()
	t.autostart = systray.AddMenuItemCheckbox("", "", false)
	t.langMenu = systray.AddMenuItem("", "")
	t.langAuto = t.langMenu.AddSubMenuItemCheckbox("", "", false)
	for _, l := range i18n.All {
		t.langItems = append(t.langItems, t.langMenu.AddSubMenuItemCheckbox(l.Name, "", false))
	}
	systray.AddSeparator()
	t.exit = systray.AddMenuItem("", "")

	trayUI.Store(t)
	t.refresh()

	onClick(t.rm0, func() { setExclude(cpu.ExcludeCore0) })
	onClick(t.rm01, func() { setExclude(cpu.ExcludeCore01) })
	onClick(t.autostart, func() { toggleAutostart(!autostartEnabled()) })
	onClick(t.langAuto, func() { setLanguage(i18n.Auto) })
	for i, item := range t.langItems {
		code := i18n.All[i].Code
		onClick(item, func() { setLanguage(code) })
	}
	onClick(t.exit, systray.Quit)

	go run()
}

func onClick(item *systray.MenuItem, f func()) {
	if item == nil {
		return
	}
	go func() {
		for range item.ClickedCh {
			f()
		}
	}()
}

// refresh updates every tray text, check mark and the icon from the current state.
func (t *tray) refresh() {
	t.mu.Lock()
	defer t.mu.Unlock()

	s := uiState()
	T := s.Lang.T
	if st := s.Status.State; st != t.lastIcon {
		systray.SetIcon(map[enforcer.State][]byte{enforcer.Idle: t.icons.idle, enforcer.OK: t.icons.ok, enforcer.Error: t.icons.err}[st])
		t.lastIcon = st
	}
	systray.SetTooltip(s.Tooltip())

	main, detail := s.StatusLines()
	t.status.SetTitle(main)
	t.detail.SetTitle(detail)
	t.rm0.SetTitle(T("remove0"))
	setChecked(t.rm0, s.Settings.Exclude == cpu.ExcludeCore0)
	t.rm01.SetTitle(T("remove01"))
	setChecked(t.rm01, s.Settings.Exclude == cpu.ExcludeCore01)
	t.autostart.SetTitle(T("autostart"))
	setChecked(t.autostart, s.Autostart)
	t.langMenu.SetTitle(T("language"))
	t.langAuto.SetTitle(T("auto"))
	setChecked(t.langAuto, s.Settings.Lang == i18n.Auto)
	for i, item := range t.langItems {
		setChecked(item, s.Settings.Lang == i18n.All[i].Code)
	}
	t.exit.SetTitle(T("exit"))
}

func setChecked(item *systray.MenuItem, on bool) {
	if on {
		item.Check()
	} else {
		item.Uncheck()
	}
}
