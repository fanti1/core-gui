// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

// Native Win32 window with a custom-drawn dark UI (no GUI framework). The controls
// behind it, for the keyboard and for screen readers, are in controls_windows.go.
// Shapes are drawn anti-aliased in Go into a DIB section (internal/canvas),
// text is drawn on top with GDI (ClearType), and the result is blitted in one go.
//
// Everything runs on the thread that called runUI; other goroutines only PostMessage.
// The window draws snapshots of the app state and never asks the system for anything.

import (
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"coregui/internal/app"
	"coregui/internal/autostart"
	"coregui/internal/canvas"
	"coregui/internal/i18n"
	"coregui/internal/ui"
	"golang.org/x/sys/windows"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	dwmapi  = windows.NewLazySystemDLL("dwmapi.dll")

	pRegisterClassExW         = user32.NewProc("RegisterClassExW")
	pCreateWindowExW          = user32.NewProc("CreateWindowExW")
	pDefWindowProcW           = user32.NewProc("DefWindowProcW")
	pGetMessageW              = user32.NewProc("GetMessageW")
	pTranslateMessage         = user32.NewProc("TranslateMessage")
	pDispatchMessageW         = user32.NewProc("DispatchMessageW")
	pPostQuitMessage          = user32.NewProc("PostQuitMessage")
	pShowWindow               = user32.NewProc("ShowWindow")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pSendMessageW             = user32.NewProc("SendMessageW")
	pAdjustWindowRectEx       = user32.NewProc("AdjustWindowRectEx")
	pGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	pLoadImageW               = user32.NewProc("LoadImageW")
	pLoadCursorW              = user32.NewProc("LoadCursorW")
	pSetCursor                = user32.NewProc("SetCursor")
	pGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	pGetSystemMetricsForDpi   = user32.NewProc("GetSystemMetricsForDpi")
	pSystemParametersInfoW    = user32.NewProc("SystemParametersInfoW")
	pIsWindowVisible          = user32.NewProc("IsWindowVisible")
	pDestroyWindow            = user32.NewProc("DestroyWindow")
	pMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	pGetFocus                 = user32.NewProc("GetFocus")
	pSetFocus                 = user32.NewProc("SetFocus")
	pGetKeyState              = user32.NewProc("GetKeyState")
	pEnableWindow             = user32.NewProc("EnableWindow")
	pValidateRect             = user32.NewProc("ValidateRect")
	pMapWindowPoints          = user32.NewProc("MapWindowPoints")
	pCallWindowProcW          = user32.NewProc("CallWindowProcW")
	pSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
	pGetSysColor              = user32.NewProc("GetSysColor")
	pOpenClipboard            = user32.NewProc("OpenClipboard")
	pCloseClipboard           = user32.NewProc("CloseClipboard")
	pEmptyClipboard           = user32.NewProc("EmptyClipboard")
	pSetClipboardData         = user32.NewProc("SetClipboardData")
	pGlobalAlloc              = kernel32.NewProc("GlobalAlloc")
	pGlobalFree               = kernel32.NewProc("GlobalFree")
	pGlobalLock               = kernel32.NewProc("GlobalLock")
	pGlobalUnlock             = kernel32.NewProc("GlobalUnlock")
	pRtlMoveMemory            = kernel32.NewProc("RtlMoveMemory")
	pPeekMessageW             = user32.NewProc("PeekMessageW")
	pIsIconic                 = user32.NewProc("IsIconic")
	pDestroyIcon              = user32.NewProc("DestroyIcon")
	pDeleteDC                 = gdi32.NewProc("DeleteDC")
	pGetDpiForSystem          = user32.NewProc("GetDpiForSystem")
	pFindWindowW              = user32.NewProc("FindWindowW")
	pInvalidateRect           = user32.NewProc("InvalidateRect")
	pBeginPaint               = user32.NewProc("BeginPaint")
	pEndPaint                 = user32.NewProc("EndPaint")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
	pSetWindowPos             = user32.NewProc("SetWindowPos")
	pGetClientRect            = user32.NewProc("GetClientRect")
	pClientToScreen           = user32.NewProc("ClientToScreen")
	pTrackMouseEvent          = user32.NewProc("TrackMouseEvent")
	pMessageBoxW              = user32.NewProc("MessageBoxW")
	pDrawTextW                = user32.NewProc("DrawTextW")
	pDrawIconEx               = user32.NewProc("DrawIconEx")
	pCreateFontW              = gdi32.NewProc("CreateFontW")
	pCreateSolidBrush         = gdi32.NewProc("CreateSolidBrush")
	pCreateCompatibleDC       = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection         = gdi32.NewProc("CreateDIBSection")
	pSelectObject             = gdi32.NewProc("SelectObject")
	pDeleteObject             = gdi32.NewProc("DeleteObject")
	pBitBlt                   = gdi32.NewProc("BitBlt")
	pGdiFlush                 = gdi32.NewProc("GdiFlush")
	pSetTextColor             = gdi32.NewProc("SetTextColor")
	pSetBkMode                = gdi32.NewProc("SetBkMode")
	pShellExecuteW            = shell32.NewProc("ShellExecuteW")
	pDwmSetWindowAttribute    = dwmapi.NewProc("DwmSetWindowAttribute")
	pGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
)

const (
	creditURL = "https://github.com/fanti1"

	windowStyle = 0x00C00000 | 0x00080000 | 0x00020000 // WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX

	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmSetCursor      = 0x0020
	wmSetIcon        = 0x0080
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmMouseLeave     = 0x02A3
	wmDisplayChange  = 0x007E
	wmCommand        = 0x0111
	wmSysColorChange = 0x0015
	wmSettingChange  = 0x001A
	wmThemeChanged   = 0x031A
	wmDpiChanged     = 0x02E0
	wmTimer          = 0x0113
	wmShow           = 0x8000 + 1 // WM_APP + 1
	wmRefresh        = 0x8000 + 2

	dtCenter   = 0x1
	dtRight    = 0x2
	dtVCenter  = 0x4
	dtWordWrap = 0x10
	dtSingle   = 0x20
	dtNoPrefix = 0x800
	dtEllipsis = 0x8000
	dtLine     = dtSingle | dtVCenter | dtNoPrefix | dtEllipsis
)

type winRect struct{ left, top, right, bottom int32 }

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSm                             uintptr
}

type winMsg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	pt             [2]int32
	private        uint32
}

type paintStruct struct {
	hdc                uintptr
	erase              int32
	rc                 winRect
	restore, incUpdate int32
	reserved           [32]byte
}

type bitmapInfoHeader struct {
	size                   uint32
	width, height          int32
	planes, bitCount       uint16
	compression, sizeImage uint32
	xPPM, yPPM             int32
	clrUsed, clrImportant  uint32
}

// settingsWindow holds the window state. Only the UI thread touches it.
type settingsWindow struct {
	app                *app.App
	tray               trayIcon
	hwnd, inst         uintptr
	dpi                int
	fonts              [ui.NumFonts]uintptr
	iconBig, iconSmall uintptr
	iconHeader         uintptr
	cursorHand         uintptr
	memDC, dib, oldBmp uintptr
	cv                 canvas.Canvas
	scene              *ui.Scene
	theme              ui.Theme
	controls           nativeControls
	hover, pressed     ui.ID
	focus              ui.ID   // control with the keyboard focus
	showFocus          bool    // only after a key was used, like Windows does
	tracked            uintptr // window asked to report when the mouse leaves
	page               ui.Page
	copied             bool
	lastNotice         *ui.Notice
}

var winHwnd atomic.Uintptr // read by other goroutines to PostMessage

// call invokes a Win32 function. uintptrescapes keeps pointers converted in the
// arguments (e.g. uintptr(unsafe.Pointer(&x))) alive and pinned during the call.
//
//go:uintptrescapes
func call(p *windows.LazyProc, args ...uintptr) uintptr {
	r, _, _ := p.Call(args...)
	return r
}

// str converts a text for a call argument: uintptr(str("text")). call keeps it alive
// until Windows is done with it.
func str(s string) unsafe.Pointer {
	p, err := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		p = new(uint16)
	}
	return unsafe.Pointer(p)
}

func colorRef(c canvas.Color) uintptr { return uintptr(c.R) | uintptr(c.G)<<8 | uintptr(c.B)<<16 }

// ---------------------------------------------------------------- lifecycle

// runUI creates the window and the tray icon and runs the message loop on this
// thread until the user exits. show=false starts in the tray (used by autostart).
func runUI(a *app.App, show bool) error {
	runtime.LockOSThread()
	w := &settingsWindow{app: a}
	w.tray = trayIcon{app: a, win: w}
	if err := w.create(); err != nil {
		messageBox(a.State().Lang.Tf("start_failed", err), 0x10 /*MB_ICONERROR*/)
		return err
	}
	w.tray.init()
	w.tray.add()
	startApp(a)
	defer a.Close(2 * time.Second)
	defer w.tray.remove()
	if show {
		w.show()
	}
	for {
		var m winMsg
		r, _, err := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case 0: // WM_QUIT
			return nil
		case -1:
			return err
		}
		if m.message == wmKeyDown && w.key(m.wParam) {
			continue
		}
		call(pTranslateMessage, uintptr(unsafe.Pointer(&m)))
		call(pDispatchMessageW, uintptr(unsafe.Pointer(&m)))
	}
}

// quit ends the message loop (UI thread only).
func quit() { call(pPostQuitMessage, 0) }

// refreshUI asks the UI thread to redraw the window and the tray. Safe from any goroutine.
func refreshUI() {
	if h := winHwnd.Load(); h != 0 {
		call(pPostMessageW, h, wmRefresh, 0, 0)
	}
}

// showExistingInstance asks an already running instance to show its window.
func showExistingInstance() {
	if h := call(pFindWindowW, uintptr(str(appID+"Window")), 0); h != 0 {
		call(pAllowSetForegroundWindow, 0xFFFFFFFF) // ASFW_ANY
		if call(pPostMessageW, h, wmShow, 0, 0) != 0 {
			return
		} // else that instance runs as administrator
	}
	messageBox(savedLanguage().T("already_running"), 0x40 /*MB_ICONINFORMATION*/)
}

// messageBox is for the few messages that have no window to appear in.
func messageBox(text string, flags uintptr) {
	call(pMessageBoxW, 0, uintptr(str(text)), uintptr(str(ui.AppName)), flags)
}

func (w *settingsWindow) px(v float64) int32 { return int32(v*float64(w.dpi)/96 + 0.5) }

func (w *settingsWindow) font(sizePx float64, weight int) uintptr {
	return call(pCreateFontW, uintptr(-w.px(sizePx)), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 0, uintptr(str("Segoe UI")))
}

func (w *settingsWindow) create() error {
	w.inst = call(pGetModuleHandleW, 0)
	w.cursorHand = call(pLoadCursorW, 0, 32649) // IDC_HAND
	class := str(appID + "Window")
	wc := wndClassEx{
		wndProc:    windows.NewCallback(w.wndProc),
		instance:   w.inst,
		cursor:     call(pLoadCursorW, 0, 32512 /*IDC_ARROW*/),
		background: call(pCreateSolidBrush, colorRef(ui.Dark.Bg)),
		className:  (*uint16)(class),
	}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return err
	}
	w.dpi = 96
	if pGetDpiForSystem.Find() == nil { // Windows 10 1607+
		w.dpi = int(call(pGetDpiForSystem))
	}

	r := winRect{0, 0, w.px(ui.Width), w.px(w.app.State().Height())}
	call(pAdjustWindowRectEx, uintptr(unsafe.Pointer(&r)), windowStyle, 0, 0)
	width, height := r.right-r.left, r.bottom-r.top
	var work winRect
	call(pSystemParametersInfoW, 0x30 /*SPI_GETWORKAREA*/, 0, uintptr(unsafe.Pointer(&work)), 0)
	x := max(work.left, (work.left+work.right-width)/2)
	y := max(work.top, (work.top+work.bottom-height)/2)
	hwnd, _, err := pCreateWindowExW.Call(0, uintptr(class), uintptr(str(ui.AppName)), windowStyle,
		uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0, 0, w.inst, 0)
	if hwnd == 0 {
		return err
	}
	w.hwnd = hwnd
	w.controls.init(w)
	w.setDPI(windowDPI(hwnd, w.dpi)) // the monitor may differ from the system DPI
	w.fit()

	w.applyTheme()
	winHwnd.Store(w.hwnd)
	return nil
}

// windowDPI returns the DPI of the monitor a window is on, or def on old systems.
func windowDPI(hwnd uintptr, def int) int {
	if hwnd != 0 && pGetDpiForWindow.Find() == nil { // Windows 10 1607+
		if dpi := int(call(pGetDpiForWindow, hwnd)); dpi != 0 {
			return dpi
		}
	}
	return def
}

// systemMetric is GetSystemMetrics for a given DPI.
func systemMetric(index, dpi int) uintptr {
	if pGetSystemMetricsForDpi.Find() == nil {
		return call(pGetSystemMetricsForDpi, uintptr(index), uintptr(dpi))
	}
	return call(pGetSystemMetrics, uintptr(index))
}

// workArea returns the part of the window's monitor that the taskbar leaves free.
func (w *settingsWindow) workArea() winRect {
	mi := struct {
		size          uint32
		monitor, work winRect
		flags         uint32
	}{size: 40}
	m := call(pMonitorFromWindow, w.hwnd, 2 /*MONITOR_DEFAULTTONEAREST*/)
	call(pGetMonitorInfoW, m, uintptr(unsafe.Pointer(&mi)))
	return mi.work
}

// setDPI (re)creates everything that depends on the DPI. On a small screen with a big
// scale the window would not fit, so it uses the largest scale that does.
func (w *settingsWindow) setDPI(dpi int) {
	const frame = 44 // title bar and borders, in DIP
	if r := w.workArea(); r.bottom > r.top {
		dpi = min(dpi, int(float64(r.bottom-r.top)*96/(w.app.State().MaxHeight()+frame)))
	}
	w.dpi = dpi
	for i, f := range ui.Fonts {
		if w.fonts[i] != 0 {
			call(pDeleteObject, w.fonts[i])
		}
		w.fonts[i] = w.font(f.Size, f.Weight)
	}
	old := []uintptr{w.iconBig, w.iconSmall, w.iconHeader}
	load := func(width, height uintptr) uintptr {
		return call(pLoadImageW, w.inst, 1, 1 /*IMAGE_ICON*/, width, height, 0)
	}
	w.iconBig = load(systemMetric(11, dpi), systemMetric(12, dpi))   // SM_CXICON, SM_CYICON
	w.iconSmall = load(systemMetric(49, dpi), systemMetric(50, dpi)) // SM_CXSMICON, SM_CYSMICON
	w.iconHeader = load(uintptr(w.px(34)), uintptr(w.px(34)))
	call(pSendMessageW, w.hwnd, wmSetIcon, 1, w.iconBig)
	call(pSendMessageW, w.hwnd, wmSetIcon, 0, w.iconSmall)
	for _, h := range old {
		if h != 0 {
			call(pDestroyIcon, h)
		}
	}
}

// fit gives the window the size its content needs. The size of the frame is measured,
// because how it scales with the DPI depends on the Windows version.
func (w *settingsWindow) fit() {
	if call(pIsIconic, w.hwnd) != 0 {
		return // show does it later
	}
	var outer, client winRect
	call(pGetWindowRect, w.hwnd, uintptr(unsafe.Pointer(&outer)))
	call(pGetClientRect, w.hwnd, uintptr(unsafe.Pointer(&client)))
	dw := w.px(ui.Width) - client.right
	dh := w.px(w.app.State().Height()) - client.bottom
	if dw != 0 || dh != 0 {
		call(pSetWindowPos, w.hwnd, 0, 0, 0, uintptr(outer.right-outer.left+dw), uintptr(outer.bottom-outer.top+dh),
			0x2|0x4|0x10 /*NOMOVE|NOZORDER|NOACTIVATE*/)
	}
}

// refresh follows a new snapshot: the height changes when a notice comes or goes. With
// the window hidden, a new notice goes to the tray instead.
func (w *settingsWindow) refresh() {
	st := w.app.State()
	if st.Notice != w.lastNotice {
		w.lastNotice = st.Notice
		if st.Notice != nil && call(pIsWindowVisible, w.hwnd) == 0 {
			w.tray.balloon(st.NoticeText(), 2 /*NIIF_WARNING*/)
		}
	}
	w.fit()
	w.invalidate()
	w.tray.update()
}

func (w *settingsWindow) show() {
	w.app.Refresh() // what other programs changed while hidden
	call(pShowWindow, w.hwnd, 1 /*SW_SHOWNORMAL*/)
	call(pSetForegroundWindow, w.hwnd)
	w.fit()
}

func (w *settingsWindow) invalidate() { call(pInvalidateRect, w.hwnd, 0, 0) }

// ---------------------------------------------------------------- drawing

// ensureBuffer (re)creates the off-screen DIB section matching the client size. It
// returns false if Windows has no memory for it.
func (w *settingsWindow) ensureBuffer(hdc uintptr, width, height int) bool {
	if w.dib != 0 && w.cv.W == width && w.cv.H == height {
		return true
	}
	w.freeBuffer()
	bi := bitmapInfoHeader{size: 40, width: int32(width), height: -int32(height), planes: 1, bitCount: 32}
	var pix unsafe.Pointer
	w.memDC = call(pCreateCompatibleDC, hdc)
	w.dib = call(pCreateDIBSection, hdc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&pix)), 0, 0)
	if w.memDC == 0 || w.dib == 0 || pix == nil {
		w.freeBuffer()
		return false
	}
	w.oldBmp = call(pSelectObject, w.memDC, w.dib)
	w.cv = canvas.Canvas{Pix: unsafe.Slice((*byte)(pix), width*height*4), W: width, H: height, Stride: width * 4}
	return true
}

func (w *settingsWindow) freeBuffer() {
	if w.oldBmp != 0 {
		call(pSelectObject, w.memDC, w.oldBmp)
	}
	if w.dib != 0 {
		call(pDeleteObject, w.dib)
	}
	if w.memDC != 0 {
		call(pDeleteDC, w.memDC)
	}
	w.memDC, w.dib, w.oldBmp, w.cv = 0, 0, 0, canvas.Canvas{}
}

// layout computes the scene for the current state and gives it to the native controls.
func (w *settingsWindow) layout() {
	v := ui.View{Page: w.page, Hover: w.hover, Copied: w.copied, DPI: w.dpi, Theme: &w.theme}
	if w.showFocus {
		v.Focus = w.focus
	}
	w.scene = ui.Layout(w.app.State(), v)
	w.controls.sync(w.scene)
}

func (w *settingsWindow) paint() {
	var ps paintStruct
	hdc := call(pBeginPaint, w.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer call(pEndPaint, w.hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc winRect
	call(pGetClientRect, w.hwnd, uintptr(unsafe.Pointer(&rc)))
	width, height := int(rc.right), int(rc.bottom)
	if width <= 0 || height <= 0 || !w.ensureBuffer(hdc, width, height) {
		return // the class background stays; the next repaint tries again
	}

	w.layout()
	w.render()
	call(pBitBlt, hdc, 0, 0, uintptr(width), uintptr(height), w.memDC, 0, 0, 0x00CC0020 /*SRCCOPY*/)
}

// render draws the scene into the buffer.
func (w *settingsWindow) render() {
	call(pGdiFlush) // GDI must be done with the buffer before Go writes to it
	w.scene.Draw(&w.cv)

	// GDI pass: icon and text on top of the shapes.
	i := gdiRect(w.scene.Icon)
	call(pDrawIconEx, w.memDC, uintptr(i.left), uintptr(i.top), w.iconHeader, uintptr(i.right-i.left), uintptr(i.bottom-i.top), 0, 0, 3)
	call(pSetBkMode, w.memDC, 1) // TRANSPARENT
	for _, t := range w.scene.Texts {
		call(pSelectObject, w.memDC, w.fonts[t.Font])
		call(pSetTextColor, w.memDC, colorRef(t.Color))
		r := gdiRect(t.Rect)
		call(pDrawTextW, w.memDC, uintptr(str(t.S)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), drawFlags[t.Align])
	}
}

var drawFlags = map[ui.Align]uintptr{ui.Left: dtLine, ui.Center: dtLine | dtCenter, ui.Right: dtLine | dtRight, ui.Wrap: dtWordWrap | dtNoPrefix}

func gdiRect(r ui.Rect) winRect {
	return winRect{int32(r.X0), int32(r.Y0), int32(r.X1), int32(r.Y1)}
}

// ---------------------------------------------------------------- input

// areaAt returns the clickable area under a client pixel.
func (w *settingsWindow) areaAt(x, y int) ui.ID {
	if w.scene == nil {
		return ui.None
	}
	return w.scene.At(x, y)
}

func (w *settingsWindow) click(id ui.ID) {
	switch id {
	case ui.OptionCPU0, ui.OptionCore0, ui.OptionCore01:
		w.app.SetMode(ui.OptionIDs[id])
	case ui.Pause:
		w.app.TogglePause()
	case ui.Retry:
		w.app.Retry()
	case ui.Autostart:
		if w.app.State().Autostart == autostart.Disabled {
			// Only the user can turn it on again, in the system's own page.
			call(pShellExecuteW, w.hwnd, uintptr(str("open")), uintptr(str("ms-settings:startupapps")), 0, 0, 1)
			break
		}
		w.app.ToggleAutostart()
	case ui.CloseToTray:
		w.app.ToggleCloseToTray()
	case ui.Language:
		w.languageMenu()
	case ui.KeepLog:
		w.app.ToggleLog()
	case ui.CopyDiagnostics:
		err := copyText(w.hwnd, strings.ReplaceAll(w.app.State().Diagnostics(osInfo()), "\n", "\r\n"))
		w.copied = err == nil
		if err != nil || w.app.State().Notice != nil {
			w.app.Report("copy_failed", err)
		}
	case ui.About:
		w.open(ui.AboutPage, ui.Back)
	case ui.Back:
		w.open(ui.Main, ui.About)
	case ui.Link:
		call(pShellExecuteW, w.hwnd, uintptr(str("open")), uintptr(str(creditURL)), 0, 0, 1)
	}
	w.invalidate()
}

// open changes the page and puts the focus where it makes sense there.
func (w *settingsWindow) open(p ui.Page, focus ui.ID) {
	w.page, w.hover, w.copied = p, ui.None, false
	w.layout()
	w.controls.focus(focus)
}

// languageMenu pops up the language list under the language row.
func (w *settingsWindow) languageMenu() {
	const base = 1000
	st := w.app.State()
	cur := st.Settings.Lang
	check := func(on bool) uintptr {
		if on {
			return mfChecked
		}
		return mfString
	}
	m := call(pCreatePopupMenu)
	defer call(pDestroyMenu, m)
	call(pAppendMenuW, m, check(cur == i18n.Auto), base, uintptr(str(st.Lang.T("auto"))))
	call(pAppendMenuW, m, mfSeparator, 0, 0)
	for i, l := range i18n.All {
		call(pAppendMenuW, m, check(cur == l.Code), uintptr(base+1+i), uintptr(str(l.Name)))
	}
	for _, h := range w.scene.Controls {
		if h.ID != ui.Language {
			continue
		}
		r := gdiRect(h.Rect)
		pt := [2]int32{r.right - w.px(160), r.bottom}
		call(pClientToScreen, w.hwnd, uintptr(unsafe.Pointer(&pt)))
		switch cmd := int(call(pTrackPopupMenu, m, tpmRetCmd, uintptr(pt[0]), uintptr(pt[1]), 0, w.hwnd, 0)); {
		case cmd == base:
			w.app.SetLanguage(i18n.Auto)
		case cmd > base && cmd <= base+len(i18n.All):
			w.app.SetLanguage(i18n.All[cmd-base-1].Code)
		}
	}
}

// mouse handles the mouse for the window and for the native controls on it. hwnd is the
// one under the mouse; x and y are always relative to the window.
func (w *settingsWindow) mouse(hwnd, msg uintptr, x, y int) uintptr {
	hover := w.hover
	switch msg {
	case wmMouseMove:
		if w.tracked != hwnd { // ask for wmMouseLeave to clear the hover state
			tme := struct {
				size, flags uint32
				hwnd        uintptr
				hover       uint32
			}{24, 2 /*TME_LEAVE*/, hwnd, 0}
			call(pTrackMouseEvent, uintptr(unsafe.Pointer(&tme)))
			w.tracked = hwnd
		}
		hover = w.areaAt(x, y)
	case wmMouseLeave:
		if w.tracked == hwnd { // else it moved between the window and a control on it
			w.tracked, hover = 0, ui.None
		}
	case wmLButtonDown:
		w.pressed = w.areaAt(x, y)
		w.showFocus = false
		w.controls.focus(w.pressed)
		w.invalidate()
	case wmLButtonUp:
		if id := w.areaAt(x, y); id != ui.None && id == w.pressed {
			w.click(id)
		}
		w.pressed = ui.None
	}
	if hover != w.hover {
		w.hover = hover
		w.invalidate()
	}
	return 0
}

func (w *settingsWindow) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		w.paint()
		return 0

	case wmEraseBkgnd:
		if w.dib != 0 {
			return 1 // everything is painted in wmPaint (no flicker)
		}

	case wmMouseMove, wmMouseLeave, wmLButtonDown, wmLButtonUp:
		return w.mouse(hwnd, msg, int(int16(lParam)), int(int16(lParam>>16)))

	case wmSetFocus: // the window was activated: the focus belongs to a control
		if w.scene == nil {
			w.layout()
		}
		if w.focus == ui.None || w.scene.Control(w.focus) == nil {
			w.focus = w.scene.Tab(ui.None, 1)
		}
		w.controls.focus(w.focus)
		return 0

	case wmCommand: // a native control was pressed by other means than bmClick
		if c := w.controls.byHwnd[lParam]; c != nil && wParam>>16 == 0 /*BN_CLICKED*/ {
			w.click(c.id)
			return 0
		}

	case wmSysColorChange, wmSettingChange, wmThemeChanged:
		w.applyTheme()

	case wmSetCursor:
		if lParam&0xFFFF == 1 /*HTCLIENT*/ && w.hover != ui.None {
			call(pSetCursor, w.cursorHand)
			return 1
		}

	case wmClose:
		switch {
		case !w.app.State().Settings.CloseToTray:
			quit()
		case !w.tray.added: // hidden, there would be no way back
			call(pShowWindow, hwnd, 6 /*SW_MINIMIZE*/)
		default:
			call(pShowWindow, hwnd, 0) // SW_HIDE: keep running in the tray
			w.page, w.copied = ui.Main, false
			w.showFocus = false
			if !w.app.State().Settings.TrayHint {
				w.app.TrayHintShown()
				w.tray.balloon(w.app.State().Lang.T("still_running"), 1 /*NIIF_INFO*/)
			}
		}
		return 0

	case wmDpiChanged:
		w.setDPI(int(wParam & 0xFFFF))
		r := *(**winRect)(unsafe.Pointer(&lParam)) // where Windows suggests to put it
		call(pSetWindowPos, hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top),
			0x4|0x10 /*NOZORDER|NOACTIVATE*/)
		w.fit()
		w.invalidate()
		w.tray.loadIcons()
		w.tray.update()
		return 0

	case wmDisplayChange:
		w.tray.loadIcons()
		w.tray.update()

	case wmTimer:
		w.tray.retry()
		return 0

	case wmShow:
		w.show()
		return 0

	case wmRefresh:
		w.refresh()
		return 0

	case wmTray:
		switch lParam & 0xFFFF {
		case wmLButtonUp:
			w.show()
		case wmRButtonUp, wmContextMenu:
			w.tray.menu()
		}
		return 0

	case w.tray.taskbarCreated: // Explorer restarted: the icon must be added again
		if msg != 0 {
			w.tray.add()
			return 0
		}
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}
