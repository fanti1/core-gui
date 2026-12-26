// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

// Native Windows tray icon (Shell_NotifyIconW), owned by the settings window and
// driven by its message loop. The context menu is rebuilt on every right click, so
// it always shows the current state and language.

import (
	"image/color"
	"unsafe"

	"coregui/internal/app"
	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/icon"
	"coregui/internal/ui"
	"golang.org/x/sys/windows"
)

var (
	pShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	pCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	pAppendMenuW              = user32.NewProc("AppendMenuW")
	pTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	pDestroyMenu              = user32.NewProc("DestroyMenu")
	pGetCursorPos             = user32.NewProc("GetCursorPos")
	pRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	pCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	pSetTimer                 = user32.NewProc("SetTimer")
	pKillTimer                = user32.NewProc("KillTimer")
	pSetMenuDefaultItem       = user32.NewProc("SetMenuDefaultItem")
)

const (
	wmTray        = 0x8000 + 3 // WM_APP + 3: tray icon callback
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmContextMenu = 0x007B

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2
	nifMsg    = 0x1
	nifIcon   = 0x2
	nifTip    = 0x4
	nifInfo   = 0x10

	mfString    = 0x0000
	mfGrayed    = 0x0001
	mfChecked   = 0x0008
	mfSeparator = 0x0800
	tpmRetCmd   = 0x0100
	tpmRightBtn = 0x0002
)

// Tray menu command IDs.
const (
	cmdOpen = 1 + iota
	cmdPause
	cmdAutostart
	cmdCloseToTray
	cmdRetry
	cmdExit
	cmdMode // + cpu.Mode
)

type notifyIconData struct {
	size                uint32
	hwnd                uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, stateMask    uint32
	info                [256]uint16
	version             uint32
	infoTitle           [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloonIcon         uintptr
}

type trayIcon struct {
	app            *app.App
	win            *settingsWindow
	icons          map[color.RGBA]uintptr
	iconSize       int
	taskbarCreated uintptr // message Explorer broadcasts after restarting
	added          bool
	notify         func(action uintptr, d *notifyIconData) bool // Shell_NotifyIconW
	failures       int
}

func (t *trayIcon) init() {
	t.notify = func(action uintptr, d *notifyIconData) bool {
		return call(pShellNotifyIconW, action, uintptr(unsafe.Pointer(d))) != 0
	}
	t.taskbarCreated = call(pRegisterWindowMessageW, uintptr(str("TaskbarCreated")))
	t.loadIcons()
}

// loadIcons creates one HICON per color at the exact size the taskbar uses, so they
// are crisp at any DPI. It does nothing if that size did not change.
func (t *trayIcon) loadIcons() {
	taskbar := call(pFindWindowW, uintptr(str("Shell_TrayWnd")), 0)
	size := int(systemMetric(49, windowDPI(taskbar, t.win.dpi))) // SM_CXSMICON
	if size == t.iconSize {
		return
	}
	old := t.icons
	t.icons, t.iconSize = map[color.RGBA]uintptr{}, size
	for _, c := range []color.RGBA{icon.Gray, icon.Green, icon.Red} {
		bits := icon.ImageData(icon.Draw(size, c)) // DIB = icon resource format
		t.icons[c] = call(pCreateIconFromResourceEx, uintptr(unsafe.Pointer(&bits[0])), uintptr(len(bits)),
			1 /*fIcon*/, 0x00030000 /*version*/, uintptr(size), uintptr(size), 0)
	}
	if t.added {
		t.update()
	}
	for _, h := range old {
		call(pDestroyIcon, h)
	}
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

func (t *trayIcon) data(flags uint32) *notifyIconData {
	s := t.app.State()
	d := &notifyIconData{hwnd: t.win.hwnd, id: 1, flags: flags, callback: wmTray, icon: t.icons[iconColor(s.Status.State)]}
	d.size = uint32(unsafe.Sizeof(*d))
	setText(d.tip[:], s.Tooltip())
	return d
}

// setText copies a text into a fixed-size field, cutting it if it does not fit.
func setText(dst []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
}

const (
	trayTimer    = 1
	trayRetryMs  = 2000
	trayPatience = 15 // failed attempts before showing the window instead
)

// add puts the icon in the tray. At logon the taskbar may not exist yet: then a timer
// tries again.
func (t *trayIcon) add() {
	t.added = t.notify(nimAdd, t.data(nifMsg|nifIcon|nifTip))
	if t.added {
		t.failures = 0
		call(pKillTimer, t.win.hwnd, trayTimer)
		return
	}
	t.failures++
	call(pSetTimer, t.win.hwnd, trayTimer, trayRetryMs, 0)
}

// retry runs on the timer. An app started hidden must not stay invisible, so after a
// while the window is shown.
func (t *trayIcon) retry() {
	t.add()
	if !t.added && t.failures == trayPatience {
		t.win.show()
	}
}

func (t *trayIcon) update() {
	if !t.added {
		return // the timer is on it
	}
	if !t.notify(nimModify, t.data(nifIcon|nifTip)) {
		t.remove()
		t.add()
	}
}

// balloon shows a notification next to the tray icon. kind is a NIIF_ value.
func (t *trayIcon) balloon(text string, kind uint32) {
	d := t.data(nifInfo)
	setText(d.info[:], text)
	setText(d.infoTitle[:], ui.AppName)
	d.infoFlags = kind
	t.notify(nimModify, d)
}

func (t *trayIcon) remove() {
	t.notify(nimDelete, t.data(0))
}

// menu shows the right-click menu at the cursor and runs the chosen command.
func (t *trayIcon) menu() {
	m := call(pCreatePopupMenu)
	add := func(flags uintptr, id uintptr, text string) { call(pAppendMenuW, m, flags, id, uintptr(str(text))) }
	check := func(on bool) uintptr {
		if on {
			return mfChecked
		}
		return 0
	}
	t.app.Refresh()
	s := t.app.State()
	T := s.Lang.T
	title, detail := s.StatusLines()
	add(mfString, cmdOpen, T("open"))
	call(pSetMenuDefaultItem, m, cmdOpen, 0) // bold, like most tray apps
	add(mfSeparator, 0, "")
	add(mfString|mfGrayed, 0, ui.Symbol(s.Status.State)+" "+title)
	add(mfString|mfGrayed, 0, detail)
	if s.Status.State != enforcer.Unsupported {
		add(mfString, cmdPause, s.PauseLabel())
	}
	if s.CanRetry() {
		add(mfString, cmdRetry, T("retry"))
	}
	add(mfSeparator, 0, "")
	add(mfString|mfGrayed, 0, T("remove_group"))
	for _, o := range s.Status.Topology.Options() {
		flags := mfString | check(s.Selected(o))
		if !o.Enabled {
			flags |= mfGrayed
		}
		add(flags, cmdMode+uintptr(o.Mode), s.OptionName(o))
	}
	add(mfSeparator, 0, "")
	label := T("autostart")
	if hint := s.AutostartHint(); hint != "" {
		label += " — " + hint
	}
	add(mfString|check(s.Autostart == autostart.On), cmdAutostart, label)
	add(mfString|check(s.Settings.CloseToTray), cmdCloseToTray, T("close_tray"))
	add(mfSeparator, 0, "")
	add(mfString, cmdExit, T("exit"))

	var pt [2]int32
	call(pGetCursorPos, uintptr(unsafe.Pointer(&pt)))
	call(pSetForegroundWindow, t.win.hwnd) // required so the menu closes when clicking elsewhere
	cmd := call(pTrackPopupMenu, m, tpmRetCmd|tpmRightBtn, uintptr(pt[0]), uintptr(pt[1]), 0, t.win.hwnd, 0)
	call(pDestroyMenu, m)
	call(pPostMessageW, t.win.hwnd, 0, 0, 0) // WM_NULL, per TrackPopupMenu docs

	switch cmd {
	case 0:
	case cmdOpen:
		t.win.show()
	case cmdPause:
		t.app.TogglePause()
	case cmdRetry:
		t.app.Retry()
	case cmdAutostart:
		t.win.click(ui.Autostart)
	case cmdCloseToTray:
		t.win.click(ui.CloseToTray)
	case cmdExit:
		quit()
	default:
		t.app.SetMode(cpu.Mode(cmd - cmdMode))
	}
}
