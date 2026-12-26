// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

// Linux UI: tray icon and menu only (StatusNotifierItem via fyne.io/systray).
// There is no settings window, which keeps the app free of GTK/Qt; the menu has
// every option, including the language submenu.

import (
	"image/color"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"coregui/internal/app"
	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
	"coregui/internal/icon"
	"coregui/internal/ui"
	"fyne.io/systray"
)

var trayUI atomic.Pointer[tray]

type tray struct {
	app   *app.App
	icons map[color.RGBA][]byte

	mu                 sync.Mutex
	shown              color.RGBA
	status, detail     *systray.MenuItem
	notice             *systray.MenuItem
	pause, retry       *systray.MenuItem
	group              *systray.MenuItem
	options            map[cpu.Mode]*systray.MenuItem
	autostart, exit    *systray.MenuItem
	log, diagnostics   *systray.MenuItem
	langMenu, langAuto *systray.MenuItem
	langItems          []*systray.MenuItem // one per language
}

// trayGrace is how long the desktop has to start its tray.
const trayGrace = 10 * time.Second

// runUI runs the tray until the user exits. Linux has no window, so show is ignored.
func runUI(a *app.App, show bool) error {
	startApp(a)
	go func() { // logout and Ctrl+C: leave in order
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGTERM, syscall.SIGINT)
		<-c
		systray.Quit()
	}()
	go func() { // at login the panel may start after the app, so give it time
		if time.Sleep(trayGrace); !hasTray() {
			notify(a.State().Lang.T("no_tray"))
		}
	}()
	systray.Run(func() { newTray(a) }, nil)
	a.Close(2 * time.Second)
	return nil
}

// refreshUI redraws the tray from the current state. Safe from any goroutine.
func refreshUI() {
	if t := trayUI.Load(); t != nil {
		t.refresh()
	}
}

// showExistingInstance tells where the running instance is: it has no window to show.
func showExistingInstance() { notify(savedLanguage().T("already_running")) }

func newTray(a *app.App) {
	t := &tray{app: a, icons: map[color.RGBA][]byte{}, options: map[cpu.Mode]*systray.MenuItem{}}
	for _, c := range []color.RGBA{icon.Gray, icon.Green, icon.Red} {
		t.icons[c] = icon.PNG(icon.Draw(64, c))
	}

	t.status = systray.AddMenuItem("", "")
	t.status.Disable()
	t.detail = systray.AddMenuItem("", "")
	t.detail.Disable()
	t.notice = systray.AddMenuItem("", "")
	t.notice.Disable()
	t.pause = systray.AddMenuItem("", "")
	t.retry = systray.AddMenuItem("", "")
	systray.AddSeparator()
	t.group = systray.AddMenuItem("", "")
	t.group.Disable()
	for _, m := range []cpu.Mode{cpu.CPU0, cpu.Core0, cpu.Core01} {
		t.options[m] = systray.AddMenuItemCheckbox("", "", false)
	}
	systray.AddSeparator()
	t.autostart = systray.AddMenuItemCheckbox("", "", false)
	t.langMenu = systray.AddMenuItem("", "")
	t.langAuto = t.langMenu.AddSubMenuItemCheckbox("", "", false)
	for _, l := range i18n.All {
		t.langItems = append(t.langItems, t.langMenu.AddSubMenuItemCheckbox(l.Name, "", false))
	}
	systray.AddSeparator()
	t.log = systray.AddMenuItemCheckbox("", "", false)
	t.diagnostics = systray.AddMenuItem("", "")
	t.exit = systray.AddMenuItem("", "")

	trayUI.Store(t)
	t.refresh()

	for m, item := range t.options {
		onClick(item, func() { a.SetMode(m) })
	}
	onClick(t.pause, a.TogglePause)
	onClick(t.retry, a.Retry)
	onClick(t.autostart, a.ToggleAutostart)
	onClick(t.langAuto, func() { a.SetLanguage(i18n.Auto) })
	for i, item := range t.langItems {
		onClick(item, func() { a.SetLanguage(i18n.All[i].Code) })
	}
	onClick(t.log, a.ToggleLog)
	onClick(t.diagnostics, func() { saveDiagnostics(a) })
	onClick(t.exit, systray.Quit)
	go func() { // what other programs changed since the last time
		for range systray.TrayOpenedCh {
			a.Refresh()
		}
	}()
}

// saveDiagnostics writes a file, because a tray without a window has no clipboard.
func saveDiagnostics(a *app.App) {
	dir, err := os.UserCacheDir()
	file := filepath.Join(dir, "coregui", "diagnostics.txt")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(file), 0o755)
	}
	if err == nil {
		err = os.WriteFile(file, []byte(a.State().Diagnostics(osInfo())), 0o600)
	}
	a.Report("copy_failed", err)
	if err == nil {
		notify(a.State().Lang.Tf("diag_saved", file))
	}
}

func onClick(item *systray.MenuItem, f func()) {
	go func() {
		for range item.ClickedCh {
			f()
		}
	}()
}

// iconColor maps a state to the color of the tray icon.
func iconColor(st enforcer.State) color.RGBA {
	switch st {
	case enforcer.Idle, enforcer.Applying, enforcer.Paused:
		return icon.Gray
	case enforcer.Verified:
		return icon.Green
	}
	return icon.Red
}

// refresh updates every tray text, check mark and the icon from the current state.
func (t *tray) refresh() {
	t.mu.Lock()
	defer t.mu.Unlock()

	s := t.app.State()
	T := s.Lang.T
	if c := iconColor(s.Status.State); c != t.shown {
		systray.SetIcon(t.icons[c])
		t.shown = c
	}
	systray.SetTooltip(s.Tooltip())

	title, detail := s.StatusLines()
	t.status.SetTitle(ui.Symbol(s.Status.State) + " " + title)
	t.detail.SetTitle(detail)
	setVisible(t.notice, s.Notice != nil)
	t.notice.SetTitle("⚠ " + s.NoticeText())
	t.pause.SetTitle(s.PauseLabel())
	setVisible(t.pause, s.Status.State != enforcer.Unsupported)
	t.retry.SetTitle(T("retry"))
	setVisible(t.retry, s.CanRetry())
	t.group.SetTitle(T("remove_group"))
	for _, item := range t.options {
		item.Hide()
	}
	for _, o := range s.Status.Topology.Options() {
		item := t.options[o.Mode]
		item.SetTitle(s.OptionName(o))
		setChecked(item, s.Selected(o))
		if o.Enabled {
			item.Enable()
		} else {
			item.Disable()
		}
		item.Show()
	}
	title = T("autostart")
	if hint := s.AutostartHint(); hint != "" {
		title += " — " + hint
	}
	t.autostart.SetTitle(title)
	setChecked(t.autostart, s.Autostart == autostart.On)
	t.langMenu.SetTitle(T("language"))
	t.langAuto.SetTitle(T("auto"))
	setChecked(t.langAuto, s.Settings.Lang == i18n.Auto)
	for i, item := range t.langItems {
		setChecked(item, s.Settings.Lang == i18n.All[i].Code)
	}
	t.log.SetTitle(T("keep_log"))
	setChecked(t.log, s.Settings.Log)
	t.diagnostics.SetTitle(T("save_diag"))
	t.exit.SetTitle(T("exit"))
}

func setVisible(item *systray.MenuItem, on bool) {
	if on {
		item.Show()
	} else {
		item.Hide()
	}
}

func setChecked(item *systray.MenuItem, on bool) {
	if on {
		item.Check()
	} else {
		item.Uncheck()
	}
}
