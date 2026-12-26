// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

// The window draws everything itself, so Windows would see one empty rectangle. To
// make it usable without a mouse or without seeing the screen, every control of the
// scene has a native BUTTON behind it, at the same place, and the status text a native
// STATIC. They draw nothing: they hold the keyboard focus and give screen readers the
// name, the role and the state through the UI Automation support Windows already has
// for its own controls.

import (
	"unsafe"

	"coregui/internal/ui"
	"golang.org/x/sys/windows"
)

const (
	wsChild   = 0x40000000
	wsVisible = 0x10000000
	wsTabStop = 0x00010000

	bsPushButton  = 0x0
	bsCheckBox    = 0x2 // its state changes only when the app says so
	bsRadioButton = 0x4
	bsNotify      = 0x4000

	bmGetCheck = 0x00F0
	bmSetCheck = 0x00F1
	bmClick    = 0x00F5

	wmSetFocus = 0x0007
	wmGetText  = 0x000D
	wmSetText  = 0x000C
	wmKeyDown  = 0x0100
	wmMouseMin = 0x0200
	wmMouseMax = 0x020E
)

type nativeControl struct {
	hwnd     uintptr
	id       ui.ID
	name     string
	rect     winRect
	on       bool
	disabled bool
	visible  bool
}

// nativeControls owns the invisible native controls.
type nativeControls struct {
	win      *settingsWindow
	byID     map[ui.ID]*nativeControl
	byHwnd   map[uintptr]*nativeControl
	summary  uintptr
	text     string
	callback uintptr
	buttonWP uintptr // window procedures of the system classes
	staticWP uintptr
}

func (n *nativeControls) init(w *settingsWindow) {
	n.win = w
	n.byID, n.byHwnd = map[ui.ID]*nativeControl{}, map[uintptr]*nativeControl{}
	n.callback = windows.NewCallback(n.proc)
}

func (n *nativeControls) create(class string, style uintptr, id int) (hwnd, old uintptr) {
	hwnd = call(pCreateWindowExW, 0, uintptr(str(class)), 0, wsChild|style, 0, 0, 0, 0, n.win.hwnd, uintptr(id), n.win.inst, 0)
	if hwnd == 0 {
		return 0, 0
	}
	const gwlpWndProc = ^uintptr(3) // -4
	return hwnd, call(pSetWindowLongPtrW, hwnd, gwlpWndProc, n.callback)
}

// sync makes the native controls match the scene. Only differences reach Windows.
func (n *nativeControls) sync(sc *ui.Scene) {
	if n.summary == 0 {
		n.summary, n.staticWP = n.create("STATIC", wsVisible, 0)
		call(pSetWindowPos, n.summary, 0, 0, 0, uintptr(sc.W), uintptr(n.win.px(60)), 0x4|0x10 /*NOZORDER|NOACTIVATE*/)
	}
	if n.text != sc.Summary {
		n.text = sc.Summary
		call(pSendMessageW, n.summary, wmSetText, 0, uintptr(str(sc.Summary)))
	}
	for _, c := range sc.Controls {
		n.update(c)
	}
	focus := call(pGetFocus)
	for id, c := range n.byID {
		if c.visible && sc.Control(id) == nil {
			c.visible = false
			call(pShowWindow, c.hwnd, 0)
			if focus == c.hwnd {
				n.focus(sc.Tab(ui.None, 1))
			}
		}
	}
}

func (n *nativeControls) update(c ui.Control) {
	have := n.byID[c.ID]
	if have == nil {
		style := map[ui.Role]uintptr{ui.Button: bsPushButton, ui.Radio: bsRadioButton, ui.Switch: bsCheckBox}[c.Role]
		have = &nativeControl{id: c.ID}
		have.hwnd, n.buttonWP = n.create("BUTTON", style|bsNotify|wsTabStop, int(c.ID))
		n.byID[c.ID], n.byHwnd[have.hwnd] = have, have
	}
	if have.name != c.Name {
		have.name = c.Name
		call(pSendMessageW, have.hwnd, wmSetText, 0, uintptr(str(c.Name)))
	}
	if have.on != c.On {
		have.on = c.On
		check := uintptr(0)
		if c.On {
			check = 1
		}
		call(pSendMessageW, have.hwnd, bmSetCheck, check, 0)
	}
	if have.disabled != c.Disabled {
		have.disabled = c.Disabled
		enable := uintptr(1)
		if c.Disabled {
			enable = 0
		}
		call(pEnableWindow, have.hwnd, enable)
	}
	if r := gdiRect(c.Rect); have.rect != r || !have.visible {
		have.rect, have.visible = r, true
		call(pSetWindowPos, have.hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top),
			0x4|0x8|0x10|0x40 /*NOZORDER|NOREDRAW|NOACTIVATE|SHOWWINDOW*/)
	}
}

// focus gives a control the keyboard focus.
func (n *nativeControls) focus(id ui.ID) {
	if c := n.byID[id]; c != nil && c.visible {
		call(pSetFocus, c.hwnd)
	}
}

// proc is the window procedure of every native control. The mouse belongs to the
// window below, and nothing is painted here.
func (n *nativeControls) proc(hwnd, msg, wParam, lParam uintptr) uintptr {
	c, old := n.byHwnd[hwnd], n.buttonWP
	if hwnd == n.summary {
		old = n.staticWP
	}
	switch {
	case msg == wmPaint:
		call(pValidateRect, hwnd, 0)
		return 0
	case msg == wmEraseBkgnd:
		return 1
	case msg == bmClick && c != nil: // how assistive technology presses a button
		n.win.click(c.id)
		return 0
	case msg == wmSetFocus && c != nil:
		n.win.setFocus(c.id)
	case msg >= wmMouseMin && msg <= wmMouseMax && msg != 0x020A && msg != 0x020E /*wheels: screen coordinates*/ :
		pt := [2]int32{int32(int16(lParam)), int32(int16(lParam >> 16))}
		call(pMapWindowPoints, hwnd, n.win.hwnd, uintptr(unsafe.Pointer(&pt)), 1)
		return n.win.mouse(hwnd, msg, int(pt[0]), int(pt[1]))
	case msg == wmMouseLeave:
		return n.win.mouse(hwnd, msg, 0, 0)
	}
	return call(pCallWindowProcW, old, hwnd, msg, wParam, lParam)
}

// key handles the keyboard. It returns false for keys that mean nothing here.
func (w *settingsWindow) key(vk uintptr) bool {
	const (
		tab, enter, escape, space = 0x09, 0x0D, 0x1B, 0x20
		arrowLeft, up, arrowRight = 0x25, 0x26, 0x27
		down, shift               = 0x28, 0x10
	)
	if w.scene == nil {
		return false
	}
	switch vk {
	case tab:
		dir := 1
		if call(pGetKeyState, shift)&0x8000 != 0 {
			dir = -1
		}
		w.moveFocus(w.scene.Tab(w.focus, dir))
	case arrowLeft, up, arrowRight, down:
		dir := 1
		if vk == arrowLeft || vk == up {
			dir = -1
		}
		to, selects := w.scene.Arrow(w.focus, dir)
		w.moveFocus(to)
		if selects {
			w.click(to)
		}
	case enter, space:
		if !w.showFocus { // the first key only shows where the focus is
			w.moveFocus(w.focus)
			break
		}
		if w.focus != ui.None {
			w.click(w.focus)
		}
	case escape:
		if w.page == ui.AboutPage {
			w.click(ui.Back)
		} else if w.app.State().Settings.CloseToTray {
			call(pPostMessageW, w.hwnd, wmClose, 0, 0)
		} else {
			call(pShowWindow, w.hwnd, 6 /*SW_MINIMIZE*/) // Esc must not end the app
		}
	default:
		return false
	}
	return true
}

func (w *settingsWindow) moveFocus(id ui.ID) {
	w.showFocus = true
	w.controls.focus(id)
	w.invalidate()
}

// setFocus notes that a control received the focus, from the keyboard or from a
// screen reader.
func (w *settingsWindow) setFocus(id ui.ID) {
	if w.focus != id {
		w.focus = id
		w.invalidate()
	}
}
