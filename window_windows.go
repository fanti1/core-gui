// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

// Native Win32 window with a custom-drawn dark UI (no GUI framework, no child
// controls). Shapes are drawn anti-aliased in Go into a DIB section (internal/canvas),
// text is drawn on top with GDI (ClearType), and the result is blitted in one go.
//
// Everything runs on the thread that called runUI; other goroutines only PostMessage.
// The window draws snapshots of the app state and never asks the system for anything.

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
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

	wmPaint       = 0x000F
	wmClose       = 0x0010
	wmEraseBkgnd  = 0x0014
	wmSetCursor   = 0x0020
	wmSetIcon     = 0x0080
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmMouseLeave  = 0x02A3
	wmShow        = 0x8000 + 1 // WM_APP + 1
	wmRefresh     = 0x8000 + 2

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
	hover, pressed     ui.ID
	tracking           bool
	page               ui.Page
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

// UTF-16 strings handed to Win32 are cached forever, so the GC can never free a
// buffer Windows is still reading. The set is small: UI texts × languages.
var (
	strMu    sync.Mutex
	strCache = map[string]*uint16{}
)

func wstr(s string) *uint16 {
	strMu.Lock()
	defer strMu.Unlock()
	p, ok := strCache[s]
	if !ok {
		p, _ = windows.UTF16PtrFromString(s)
		strCache[s] = p
	}
	return p
}

func utf16(s string) uintptr { return uintptr(unsafe.Pointer(wstr(s))) }

func colorRef(c canvas.Color) uintptr { return uintptr(c.R) | uintptr(c.G)<<8 | uintptr(c.B)<<16 }

// ---------------------------------------------------------------- lifecycle

// runUI creates the window and the tray icon and runs the message loop on this
// thread until the user exits. show=false starts in the tray (used by autostart).
func runUI(a *app.App, show bool) {
	runtime.LockOSThread()
	enableDarkMenus()
	w := &settingsWindow{app: a}
	w.tray = trayIcon{app: a, win: w}
	w.create()
	w.tray.init()
	w.tray.add()
	startApp(a)
	if show {
		w.show()
	}
	var m winMsg
	for call(pGetMessageW, uintptr(unsafe.Pointer(&m)), 0, 0, 0) != 0 {
		call(pTranslateMessage, uintptr(unsafe.Pointer(&m)))
		call(pDispatchMessageW, uintptr(unsafe.Pointer(&m)))
	}
	a.Close(2 * time.Second)
	w.tray.remove()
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
	if h := call(pFindWindowW, utf16(appID+"Window"), 0); h != 0 {
		call(pAllowSetForegroundWindow, 0xFFFFFFFF) // ASFW_ANY
		call(pPostMessageW, h, wmShow, 0, 0)
		return
	}
	messageBox(savedLanguage().T("already_running"), 0x40 /*MB_ICONINFORMATION*/)
}

// messageBox is for the few messages that have no window to appear in.
func messageBox(text string, flags uintptr) {
	call(pMessageBoxW, 0, utf16(text), utf16(ui.AppName), flags)
}

// enableDarkMenus makes popup menus (tray, language) dark. It uses uxtheme's
// SetPreferredAppMode / FlushMenuThemes (ordinals 135/136, Windows 10 1903+);
// on older systems it silently does nothing.
func enableDarkMenus() {
	h, err := windows.LoadLibraryEx("uxtheme.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return
	}
	if p, err := windows.GetProcAddressByOrdinal(h, 135); err == nil {
		syscall.SyscallN(p, 2) // ForceDark
	}
	if p, err := windows.GetProcAddressByOrdinal(h, 136); err == nil {
		syscall.SyscallN(p)
	}
}

func (w *settingsWindow) px(v float64) int32 { return int32(v*float64(w.dpi)/96 + 0.5) }

func (w *settingsWindow) font(sizePx float64, weight int) uintptr {
	return call(pCreateFontW, uintptr(-w.px(sizePx)), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 0, utf16("Segoe UI"))
}

func (w *settingsWindow) create() {
	w.inst = call(pGetModuleHandleW, 0)
	w.dpi = 96
	if pGetDpiForSystem.Find() == nil {
		w.dpi = int(call(pGetDpiForSystem))
	}
	for i, f := range ui.Fonts {
		w.fonts[i] = w.font(f.Size, f.Weight)
	}
	w.cursorHand = call(pLoadCursorW, 0, 32649) // IDC_HAND

	w.iconBig = call(pLoadImageW, w.inst, 1, 1 /*IMAGE_ICON*/, call(pGetSystemMetrics, 11), call(pGetSystemMetrics, 12), 0)
	w.iconSmall = call(pLoadImageW, w.inst, 1, 1, call(pGetSystemMetrics, 49), call(pGetSystemMetrics, 50), 0)
	w.iconHeader = call(pLoadImageW, w.inst, 1, 1, uintptr(w.px(34)), uintptr(w.px(34)), 0)

	wc := wndClassEx{
		wndProc:    windows.NewCallback(w.wndProc),
		instance:   w.inst,
		icon:       w.iconBig,
		iconSm:     w.iconSmall,
		cursor:     call(pLoadCursorW, 0, 32512 /*IDC_ARROW*/),
		background: call(pCreateSolidBrush, colorRef(ui.Background)),
		className:  wstr(appID + "Window"),
	}
	wc.size = uint32(unsafe.Sizeof(wc))
	call(pRegisterClassExW, uintptr(unsafe.Pointer(&wc)))

	ww, wh := w.outerSize()
	x := (int32(call(pGetSystemMetrics, 0)) - ww) / 2
	y := (int32(call(pGetSystemMetrics, 1)) - wh) / 2
	w.hwnd = call(pCreateWindowExW, 0, utf16(appID+"Window"), utf16(ui.AppName), windowStyle,
		uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, w.inst, 0)
	call(pSendMessageW, w.hwnd, wmSetIcon, 1, w.iconBig)
	call(pSendMessageW, w.hwnd, wmSetIcon, 0, w.iconSmall)

	dark := int32(1) // dark title bar: attribute 20 on Windows 11 / 10 20H1+, 19 on older 10
	if call(pDwmSetWindowAttribute, w.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4) != 0 {
		call(pDwmSetWindowAttribute, w.hwnd, 19, uintptr(unsafe.Pointer(&dark)), 4)
	}
	winHwnd.Store(w.hwnd)
}

// outerSize returns the window size, frame included, for the current content.
func (w *settingsWindow) outerSize() (width, height int32) {
	r := winRect{0, 0, w.px(ui.Width), w.px(w.app.State().Height())}
	call(pAdjustWindowRectEx, uintptr(unsafe.Pointer(&r)), windowStyle, 0, 0)
	return r.right - r.left, r.bottom - r.top
}

// refresh follows a new snapshot: the height changes when a notice comes or goes.
func (w *settingsWindow) refresh() {
	width, height := w.outerSize()
	var r winRect
	call(pGetWindowRect, w.hwnd, uintptr(unsafe.Pointer(&r)))
	if r.bottom-r.top != height || r.right-r.left != width {
		call(pSetWindowPos, w.hwnd, 0, 0, 0, uintptr(width), uintptr(height), 0x2|0x4|0x10 /*NOMOVE|NOZORDER|NOACTIVATE*/)
	}
	w.invalidate()
	w.tray.update()
}

func (w *settingsWindow) show() {
	w.app.Refresh() // what other programs changed while hidden
	call(pShowWindow, w.hwnd, 1 /*SW_SHOWNORMAL*/)
	call(pSetForegroundWindow, w.hwnd)
}

func (w *settingsWindow) invalidate() { call(pInvalidateRect, w.hwnd, 0, 0) }

// ---------------------------------------------------------------- drawing

// ensureBuffer (re)creates the off-screen DIB section matching the client size.
func (w *settingsWindow) ensureBuffer(hdc uintptr, width, height int) {
	if w.memDC != 0 && w.cv.W == width && w.cv.H == height {
		return
	}
	if w.memDC != 0 {
		call(pSelectObject, w.memDC, w.oldBmp)
		call(pDeleteObject, w.dib)
	} else {
		w.memDC = call(pCreateCompatibleDC, hdc)
	}
	bi := bitmapInfoHeader{size: 40, width: int32(width), height: -int32(height), planes: 1, bitCount: 32}
	var pix unsafe.Pointer
	w.dib = call(pCreateDIBSection, hdc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&pix)), 0, 0)
	w.oldBmp = call(pSelectObject, w.memDC, w.dib)
	w.cv = canvas.Canvas{Pix: unsafe.Slice((*byte)(pix), width*height*4), W: width, H: height, Stride: width * 4}
}

func (w *settingsWindow) paint() {
	var ps paintStruct
	hdc := call(pBeginPaint, w.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer call(pEndPaint, w.hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc winRect
	call(pGetClientRect, w.hwnd, uintptr(unsafe.Pointer(&rc)))
	width, height := int(rc.right), int(rc.bottom)
	if width <= 0 || height <= 0 {
		return
	}
	w.ensureBuffer(hdc, width, height)
	call(pGdiFlush) // GDI must be done with the buffer before Go writes to it

	w.scene = ui.Layout(w.app.State(), w.page, w.hover, w.dpi)
	w.scene.Draw(&w.cv)

	// GDI pass: icon and text on top of the shapes.
	i := gdiRect(w.scene.Icon)
	call(pDrawIconEx, w.memDC, uintptr(i.left), uintptr(i.top), w.iconHeader, uintptr(i.right-i.left), uintptr(i.bottom-i.top), 0, 0, 3)
	call(pSetBkMode, w.memDC, 1) // TRANSPARENT
	for _, t := range w.scene.Texts {
		call(pSelectObject, w.memDC, w.fonts[t.Font])
		call(pSetTextColor, w.memDC, colorRef(t.Color))
		r := gdiRect(t.Rect)
		call(pDrawTextW, w.memDC, utf16(t.S), ^uintptr(0), uintptr(unsafe.Pointer(&r)), drawFlags[t.Align])
	}
	call(pBitBlt, hdc, 0, 0, uintptr(width), uintptr(height), w.memDC, 0, 0, 0x00CC0020 /*SRCCOPY*/)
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
			call(pShellExecuteW, w.hwnd, utf16("open"), utf16("ms-settings:startupapps"), 0, 0, 1)
			break
		}
		w.app.ToggleAutostart()
	case ui.CloseToTray:
		w.app.ToggleCloseToTray()
	case ui.Language:
		w.languageMenu()
	case ui.About:
		w.page, w.hover = ui.AboutPage, ui.None
	case ui.Back:
		w.page, w.hover = ui.Main, ui.None
	case ui.Link:
		call(pShellExecuteW, w.hwnd, utf16("open"), utf16(creditURL), 0, 0, 1)
	}
	w.invalidate()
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
	call(pAppendMenuW, m, check(cur == i18n.Auto), base, utf16(st.Lang.T("auto")))
	call(pAppendMenuW, m, mfSeparator, 0, 0)
	for i, l := range i18n.All {
		call(pAppendMenuW, m, check(cur == l.Code), uintptr(base+1+i), utf16(l.Name))
	}
	for _, h := range w.scene.Areas {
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

func (w *settingsWindow) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	x, y := int32(int16(lParam)), int32(int16(lParam>>16))
	switch msg {
	case wmPaint:
		w.paint()
		return 0

	case wmEraseBkgnd:
		return 1 // everything is painted in wmPaint (no flicker)

	case wmMouseMove:
		if !w.tracking { // ask for wmMouseLeave to clear the hover state
			tme := struct {
				size, flags uint32
				hwnd        uintptr
				hover       uint32
			}{24, 2 /*TME_LEAVE*/, hwnd, 0}
			call(pTrackMouseEvent, uintptr(unsafe.Pointer(&tme)))
			w.tracking = true
		}
		if id := w.areaAt(int(x), int(y)); id != w.hover {
			w.hover = id
			w.invalidate()
		}
		return 0

	case wmMouseLeave:
		w.tracking = false
		if w.hover != ui.None {
			w.hover = ui.None
			w.invalidate()
		}
		return 0

	case wmLButtonDown:
		w.pressed = w.areaAt(int(x), int(y))
		return 0

	case wmLButtonUp:
		if id := w.areaAt(int(x), int(y)); id != ui.None && id == w.pressed {
			w.click(id)
		}
		w.pressed = ui.None
		return 0

	case wmSetCursor:
		if lParam&0xFFFF == 1 /*HTCLIENT*/ && w.hover != ui.None {
			call(pSetCursor, w.cursorHand)
			return 1
		}

	case wmClose:
		if w.app.State().Settings.CloseToTray {
			call(pShowWindow, hwnd, 0) // SW_HIDE: keep running in the tray
			w.page = ui.Main
		} else {
			quit()
		}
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
