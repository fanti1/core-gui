// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"coregui/internal/canvas"
	"coregui/internal/ui"
	"golang.org/x/sys/windows"
)

// highContrast reports whether the user turned on a Windows contrast theme.
func highContrast() bool {
	hc := struct {
		size, flags uint32
		scheme      uintptr
	}{size: 16}
	ok := call(pSystemParametersInfoW, 0x42 /*SPI_GETHIGHCONTRAST*/, uintptr(hc.size), uintptr(unsafe.Pointer(&hc)), 0)
	return ok != 0 && hc.flags&1 /*HCF_HIGHCONTRASTON*/ != 0
}

// currentTheme is the dark look, or the system colors in a contrast theme.
func currentTheme() ui.Theme {
	if !highContrast() {
		return ui.Dark
	}
	c := func(index uintptr) canvas.Color {
		v := call(pGetSysColor, index)
		return canvas.Color{R: uint8(v), G: uint8(v >> 8), B: uint8(v >> 16)}
	}
	// COLOR_WINDOW, WINDOWTEXT, HIGHLIGHT, HIGHLIGHTTEXT, GRAYTEXT, HOTLIGHT
	return ui.HighContrast(c(5), c(8), c(13), c(14), c(17), c(26))
}

// applyTheme follows the system settings: colors, title bar and menus.
func (w *settingsWindow) applyTheme() {
	w.theme = currentTheme()
	dark := int32(1)
	mode := uintptr(2) // ForceDark
	if w.theme != ui.Dark {
		dark, mode = 0, 0
	}
	// Dark title bar: attribute 20 on Windows 11 / 10 20H1+, 19 on older 10.
	if call(pDwmSetWindowAttribute, w.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4) != 0 {
		call(pDwmSetWindowAttribute, w.hwnd, 19, uintptr(unsafe.Pointer(&dark)), 4)
	}
	setMenuTheme(mode)
	w.invalidate()
}

// setMenuTheme makes popup menus (tray, language) dark or normal. It uses uxtheme's
// SetPreferredAppMode / FlushMenuThemes (ordinals 135/136, Windows 10 1903+); on older
// systems it silently does nothing.
func setMenuTheme(mode uintptr) {
	h, err := windows.LoadLibraryEx("uxtheme.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return
	}
	if p, err := windows.GetProcAddressByOrdinal(h, 135); err == nil {
		syscall.SyscallN(p, mode)
	}
	if p, err := windows.GetProcAddressByOrdinal(h, 136); err == nil {
		syscall.SyscallN(p)
	}
}

// osInfo describes the system for the diagnostics.
func osInfo() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("Windows %d.%d.%d %s", v.MajorVersion, v.MinorVersion, v.BuildNumber, runtime.GOARCH)
}

// copyText puts a text in the clipboard.
func copyText(owner uintptr, text string) error {
	const cfUnicodeText, gmemMoveable = 13, 2
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	if r, _, err := pOpenClipboard.Call(owner); r == 0 {
		return err
	}
	defer call(pCloseClipboard)
	call(pEmptyClipboard)
	h := call(pGlobalAlloc, gmemMoveable, uintptr(len(u)*2))
	if h == 0 {
		return errors.New("out of memory")
	}
	p := call(pGlobalLock, h)
	if p == 0 {
		call(pGlobalFree, h)
		return errors.New("out of memory")
	}
	call(pRtlMoveMemory, p, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	call(pGlobalUnlock, h)
	if r, _, err := pSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		call(pGlobalFree, h) // the clipboard did not take it
		return err
	}
	return nil
}
