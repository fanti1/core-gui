// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"coregui/internal/app"
	"coregui/internal/autostart"
	"coregui/internal/canvas"
	"coregui/internal/config"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"coregui/internal/i18n"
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

var testWindows int

// newTestWindow creates the real window, hidden, with a tray icon that is not shown.
func newTestWindow(t *testing.T) *settingsWindow {
	t.Helper()
	runtime.LockOSThread()
	old := appID
	testWindows++ // a window class can be registered only once
	appID = fmt.Sprintf("CoreGUI-%s-%d", t.Name(), testWindows)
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
		sc := ui.Layout(w.app.State(), ui.View{DPI: w.dpi, Theme: &ui.Dark})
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

// everyState has a snapshot for each state, with the longest texts it can show.
func everyState(l *i18n.Language) (out []*ui.State) {
	topo, _ := noCS2{}.Topology()
	for st := range enforcer.NumStates {
		s := &ui.State{Settings: config.Default(), Lang: l, Version: "10.10.10", Autostart: autostart.State(int(st) % 4)}
		s.Status = enforcer.Status{State: st, Mode: cpu.Core01, Topology: topo, Excluded: topo.Excluded(cpu.Core01)}
		s.Status.Target, _ = cpu.Target(topo.All(), s.Status.Excluded)
		s.Settings.Mode = cpu.Core01
		switch st {
		case enforcer.Verified:
			s.Status.PIDs, s.Status.Actual = []int{123456}, s.Status.Target
		case enforcer.Failed:
			s.Status.Err = cpu.ErrNotEnough
			s.Notice = &ui.Notice{Key: "autostart_failed", Err: errors.New("The process cannot access the file.")}
		case enforcer.NoPermission:
			s.Status.Err = fs.ErrPermission
			s.Notice = &ui.Notice{Key: "save_failed", Err: errors.New("There is not enough space on the disk.")}
		}
		out = append(out, s)
	}
	return out
}

// No text may be cut in any language, state, page or scale. Measured by GDI itself, with
// the fonts of the window. COREGUI_RENDER_DIR=dir also saves every image, to look at.
func TestTextsFit(t *testing.T) {
	w := newTestWindow(t)
	dir := os.Getenv("COREGUI_RENDER_DIR")
	for _, dpi := range []int{96, 120, 144, 192} {
		for i, f := range ui.Fonts { // setDPI may choose less on a small screen
			call(pDeleteObject, w.fonts[i])
			w.dpi = dpi
			w.fonts[i] = w.font(f.Size, f.Weight)
		}
		check := func(name string, st *ui.State, v ui.View) {
			v.DPI = dpi
			sc := ui.Layout(st, v)
			if !w.ensureBuffer(0, sc.W, sc.H) {
				t.Fatal("no buffer")
			}
			for _, x := range sc.Texts {
				r, box := gdiRect(x.Rect), gdiRect(x.Rect)
				call(pSelectObject, w.memDC, w.fonts[x.Font])
				flags := drawFlags[x.Align]&^dtEllipsis | 0x400 /*DT_CALCRECT*/
				call(pDrawTextW, w.memDC, uintptr(str(x.S)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
				if r.right-r.left > box.right-box.left || r.bottom-r.top > box.bottom-box.top+1 {
					t.Errorf("%s, %d DPI: %q needs %dx%d, has %dx%d", name, dpi,
						x.S, r.right-r.left, r.bottom-r.top, box.right-box.left, box.bottom-box.top)
				}
			}
			if dir != "" && dpi == 96 {
				w.scene = sc
				w.render()
				savePNG(t, w, filepath.Join(dir, name+".png"))
			}
		}
		for i := range i18n.All {
			l := &i18n.All[i]
			for _, st := range everyState(l) {
				for _, page := range []ui.Page{ui.Main, ui.AboutPage} {
					check(fmt.Sprintf("%s-%d-%s", l.Code, page, st.Status.State), st,
						ui.View{Page: page, Theme: &ui.Dark, Copied: st.Status.State == enforcer.Paused})
				}
			}
		}
		// Other machines: 4 to 64 CPUs, with and without two threads per core.
		black, white := canvas.Hex(0), canvas.Hex(0xffffff)
		contrast := ui.HighContrast(black, white, canvas.Hex(0x8ee3f0), canvas.Hex(0x263b50), canvas.Hex(0xa6a6a6), canvas.Hex(0x75e9fc))
		for name, topo := range map[string]cpu.Topology{
			"cpus-4": cpu.NewTopology(0xF, nil), "cpus-8": pairs(4), "cpus-32": pairs(16), "cpus-64": pairs(32),
			"cores-64": cpu.NewTopology(1<<64-1, nil), "contrast": pairs(8),
		} {
			st := everyState(&i18n.All[0])[enforcer.Verified]
			st.Status.Topology, st.Status.Excluded = topo, topo.Excluded(cpu.Core01)
			st.Status.Target, _ = cpu.Target(topo.All(), st.Status.Excluded)
			st.Status.Actual = st.Status.Target
			v := ui.View{Theme: &ui.Dark}
			if name == "contrast" {
				v.Theme, v.Focus = &contrast, ui.OptionCore0
			}
			check(name, st, v)
		}
	}
}

// pairs has n cores with two threads each, numbered like Windows does.
func pairs(n int) cpu.Topology {
	var all cpu.Mask
	var cores []cpu.Mask
	for i := range n {
		cores = append(cores, 0b11<<(2*i))
		all |= 0b11 << (2 * i)
	}
	return cpu.NewTopology(all, cores)
}

func savePNG(t *testing.T, w *settingsWindow, file string) {
	t.Helper()
	call(pGdiFlush)
	img := image.NewNRGBA(image.Rect(0, 0, w.cv.W, w.cv.H))
	for i := 0; i < len(w.cv.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = w.cv.Pix[i+2], w.cv.Pix[i+1], w.cv.Pix[i], 255
	}
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func nativeText(hwnd uintptr) string {
	buf := make([]uint16, 512)
	call(pSendMessageW, hwnd, wmGetText, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	return windows.UTF16ToString(buf)
}

// pump handles the messages already in the queue, like the message loop does.
func pump(w *settingsWindow) {
	var m winMsg
	for call(pPeekMessageW, uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1 /*PM_REMOVE*/) != 0 {
		call(pDispatchMessageW, uintptr(unsafe.Pointer(&m)))
	}
}

// The native controls are what screen readers see: names, roles, states and places.
func TestNativeControls(t *testing.T) {
	w := newTestWindow(t)
	w.layout()
	if got := nativeText(w.controls.summary); got != w.scene.Summary || got == "" {
		t.Errorf("summary %q", got)
	}
	for _, c := range w.scene.Controls {
		n := w.controls.byID[c.ID]
		if n == nil || nativeText(n.hwnd) != c.Name {
			t.Fatalf("%q has no native control", c.Name)
		}
		if on := call(pSendMessageW, n.hwnd, bmGetCheck, 0, 0) == 1; on != c.On {
			t.Errorf("%q: checked %v, want %v", c.Name, on, c.On)
		}
		r := winRect{}
		call(pGetWindowRect, n.hwnd, uintptr(unsafe.Pointer(&r)))
		call(pMapWindowPoints, 0, w.hwnd, uintptr(unsafe.Pointer(&r)), 2)
		if r != gdiRect(c.Rect) {
			t.Errorf("%q is at %v, want %v", c.Name, r, gdiRect(c.Rect))
		}
	}
	// Pressing one like a screen reader does, and following the page change.
	call(pSendMessageW, w.controls.byID[ui.About].hwnd, bmClick, 0, 0)
	if w.page != ui.AboutPage || w.controls.byID[ui.Pause].visible || !w.controls.byID[ui.Back].visible {
		t.Error("About did not open")
	}
}

// The whole window can be used with the keyboard.
func TestKeys(t *testing.T) {
	const tab, enter, escape, space, arrowRight = 0x09, 0x0D, 0x1B, 0x20, 0x27
	w := newTestWindow(t)
	startApp(w.app)
	defer w.app.Close(5 * time.Second)
	w.show()
	call(pSetFocus, w.hwnd)
	if w.focus != ui.Pause || w.showFocus {
		t.Fatalf("initial focus %v, visible %v", w.focus, w.showFocus)
	}
	wait := func(what string, ok func(*ui.State) bool) {
		t.Helper()
		for range 200 {
			if ok(w.app.State()) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%s: nothing happened", what)
	}
	// The first key must already work: a screen reader has announced the focus.
	w.key(space)
	wait("Space", func(s *ui.State) bool { return s.Status.State == enforcer.Paused })
	w.key(space)
	wait("Space again", func(s *ui.State) bool { return s.Status.State != enforcer.Paused })
	w.key(tab)
	if w.focus != ui.OptionCore0 || !w.showFocus {
		t.Fatalf("Tab went to %v", w.focus)
	}
	w.key(arrowRight)
	wait("arrow", func(s *ui.State) bool { return s.Settings.Mode == cpu.Core01 })
	w.key(tab)
	w.key(tab)
	w.key(enter)
	wait("Enter on a switch", func(s *ui.State) bool { return !s.Settings.CloseToTray })
	w.key(enter)
	wait("Enter again", func(s *ui.State) bool { return s.Settings.CloseToTray })
	w.key(tab)
	w.key(tab)
	w.key(enter)
	if w.page != ui.AboutPage || w.focus != ui.Back {
		t.Fatalf("page %v, focus %v", w.page, w.focus)
	}
	w.key(escape)
	if w.page != ui.Main || w.focus != ui.About {
		t.Fatalf("page %v, focus %v", w.page, w.focus)
	}
	hints := 0
	w.tray.notify = func(_ uintptr, d *notifyIconData) bool {
		if d.flags&nifInfo != 0 {
			hints++
		}
		return true
	}
	for range 3 { // the notice is shown once, ever
		w.show()
		w.key(escape)
		pump(w)
		if call(pIsWindowVisible, w.hwnd) != 0 {
			t.Fatal("Esc did not close to the tray")
		}
		wait("tray hint", func(s *ui.State) bool { return s.Settings.TrayHint })
	}
	if hints != 1 {
		t.Errorf("%d notices, want 1", hints)
	}
	if w.key('Q') {
		t.Error("unknown keys must be left to Windows")
	}
}

// The mouse over a native control must reach the window below it.
func TestMouseThroughControls(t *testing.T) {
	w := newTestWindow(t)
	w.layout()
	n := w.controls.byID[ui.About]
	at := uintptr(5 | 5<<16)
	call(pSendMessageW, n.hwnd, wmMouseMove, 0, at)
	if w.hover != ui.About {
		t.Errorf("hover %v", w.hover)
	}
	call(pSendMessageW, w.hwnd, wmMouseLeave, 0, 0) // the window reports it late
	if w.hover != ui.About {
		t.Error("the hover state flickers")
	}
	call(pSendMessageW, n.hwnd, wmLButtonDown, 1, at)
	call(pSendMessageW, n.hwnd, wmLButtonUp, 0, at)
	if w.page != ui.AboutPage {
		t.Error("the click was lost")
	}
}
