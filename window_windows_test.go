// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"coregui/internal/app"
	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/ui"
	"golang.org/x/sys/windows"
)

// noCS2 is a machine with 16 CPUs where CS2 never runs. It never touches the real
// system: no process list, no registry.
type noCS2 struct{}

func (noCS2) Find() ([]int, error) { return nil, nil }
func (noCS2) Topology() (cpu.Topology, error) {
	return cpu.NewTopology(0xFFFF, []cpu.Mask{0x3, 0xC, 0x30, 0xC0, 0x300, 0xC00, 0x3000, 0xC000}), nil
}
func (noCS2) Open(int, bool) (enforcer.Process, error) { return nil, enforcer.ErrGone }
func (noCS2) Languages() []string                      { return []string{"en"} }
func (noCS2) Autostart() autostart.State               { return autostart.Off }
func (noCS2) SetAutostart(bool) error                  { return nil }

// newTestWindow creates the real window, hidden, with a tray icon that is not shown.
func newTestWindow(t *testing.T) *settingsWindow {
	t.Helper()
	runtime.LockOSThread()
	old := appID
	appID = "CoreGUI-" + t.Name()
	t.Cleanup(func() { appID = old })
	a := app.New(noCS2{}, filepath.Join(t.TempDir(), "config"), "1.2.3", func() {})
	w := &settingsWindow{app: a}
	w.tray = trayIcon{app: a, win: w}
	if err := w.create(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		winHwnd.Store(0)
		call(pDestroyWindow, w.hwnd)
	})
	w.tray.init()
	w.tray.notify = func(uintptr, *notifyIconData) bool { return true }
	w.tray.add()
	return w
}

func clientSize(w *settingsWindow) (int, int) {
	var r winRect
	call(pGetClientRect, w.hwnd, uintptr(unsafe.Pointer(&r)))
	return int(r.right), int(r.bottom)
}

// B5: moving to a monitor with another scale resizes and redraws everything for it. If
// the window would not fit on that monitor, it uses a smaller scale.
func TestDPIChange(t *testing.T) {
	w := newTestWindow(t)
	for _, dpi := range []int{144, 192, 96, 120} {
		font, small := w.fonts[ui.FontBody], w.iconSmall
		suggested := winRect{100, 100, 700, 900}
		call(pSendMessageW, w.hwnd, wmDpiChanged, uintptr(dpi|dpi<<16), uintptr(unsafe.Pointer(&suggested)))
		sc := ui.Layout(w.app.State(), ui.Main, ui.None, w.dpi)
		if width, height := clientSize(w); width != sc.W || height != sc.H {
			t.Errorf("%d DPI: client %dx%d, want %dx%d", dpi, width, height, sc.W, sc.H)
		}
		var outer winRect
		call(pGetWindowRect, w.hwnd, uintptr(unsafe.Pointer(&outer)))
		work := w.workArea()
		if fits := outer.bottom-outer.top <= work.bottom-work.top; !fits || w.dpi > dpi {
			t.Errorf("%d DPI: %v does not fit in %v (used %d)", dpi, outer, work, w.dpi)
		}
		if screen := work.bottom - work.top; screen >= 1000 && dpi <= 144 && w.dpi != dpi {
			t.Errorf("%d DPI: used %d although the screen has room", dpi, w.dpi)
		}
		if w.fonts[ui.FontBody] == 0 || w.fonts[ui.FontBody] == font || w.iconSmall == 0 || w.iconSmall == small {
			t.Errorf("%d DPI: fonts or icons were not recreated", dpi)
		}
		hdc := call(pCreateCompatibleDC, 0)
		if !w.ensureBuffer(hdc, sc.W, sc.H) || len(w.cv.Pix) != sc.W*sc.H*4 {
			t.Errorf("%d DPI: no buffer", dpi)
		}
		call(pDeleteDC, hdc)
	}
}

// B9: Windows may have no memory for the buffer. That must not crash, and the next
// repaint must work.
func TestBufferFailure(t *testing.T) {
	w := newTestWindow(t)
	if w.ensureBuffer(0, 1<<20, 1<<20) {
		t.Error("a 4 TB bitmap was created")
	}
	if w.dib != 0 || w.memDC != 0 || w.cv.Pix != nil {
		t.Error("the failed buffer was not cleaned up")
	}
	if !w.ensureBuffer(0, 100, 100) {
		t.Error("did not recover")
	}
}

// B9: an app started hidden at logon, before the taskbar exists, must not stay invisible.
func TestTrayFailure(t *testing.T) {
	w := newTestWindow(t)
	works := false
	w.tray.notify = func(uintptr, *notifyIconData) bool { return works }
	visible := func() bool { return call(pIsWindowVisible, w.hwnd) != 0 }

	w.tray.update() // the taskbar died: the icon cannot be updated nor added again
	if w.tray.added {
		t.Fatal("the failure was not noticed")
	}
	for range trayPatience - 2 {
		w.tray.retry()
	}
	if visible() {
		t.Error("the window was shown too early")
	}
	w.tray.retry()
	if !visible() {
		t.Error("no icon and no window: the app is invisible")
	}
	call(pSendMessageW, w.hwnd, wmClose, 0, 0)
	if !visible() || call(pIsIconic, w.hwnd) == 0 {
		t.Error("without a tray icon, closing must minimize instead of hiding")
	}
	works = true
	w.tray.retry()
	if !w.tray.added || w.tray.failures != 0 {
		t.Error("did not recover")
	}
	w.show()
	call(pSendMessageW, w.hwnd, wmClose, 0, 0)
	if visible() {
		t.Error("with a tray icon, closing must hide the window")
	}
}

// C1: texts with PIDs and errors must not pile up, and a NUL must not break a call.
func TestStr(t *testing.T) {
	if got := windows.UTF16PtrToString((*uint16)(str("a\x00b"))); got != "ab" {
		t.Errorf("%q", got)
	}
}
