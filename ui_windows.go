//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pRegisterClassExW = user32.NewProc("RegisterClassExW")
	pCreateWindowExW  = user32.NewProc("CreateWindowExW")
	pDefWindowProcW   = user32.NewProc("DefWindowProcW")
	pGetMessageW      = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessageW = user32.NewProc("DispatchMessageW")
	pPostQuitMessage  = user32.NewProc("PostQuitMessage")
	pPostMessageW     = user32.NewProc("PostMessageW")
	pInvalidateRect   = user32.NewProc("InvalidateRect")
	pBeginPaint       = user32.NewProc("BeginPaint")
	pEndPaint         = user32.NewProc("EndPaint")
	pFillRect         = user32.NewProc("FillRect")
	pFrameRect        = user32.NewProc("FrameRect")
	pLoadCursorW      = user32.NewProc("LoadCursorW")
	pLoadIconW        = user32.NewProc("LoadIconW")
	pShowWindow       = user32.NewProc("ShowWindow")
	pUpdateWindow     = user32.NewProc("UpdateWindow")
	pGetClientRect    = user32.NewProc("GetClientRect")
	pGetWindowRect    = user32.NewProc("GetWindowRect")
	pCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	pAppendMenuW      = user32.NewProc("AppendMenuW")
	pTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	pDestroyMenu      = user32.NewProc("DestroyMenu")
	pGetCursorPos     = user32.NewProc("GetCursorPos")
	pSetForegroundWnd = user32.NewProc("SetForegroundWindow")
	pSysParamsInfo    = user32.NewProc("SystemParametersInfoW")
	pIsWindowVisible  = user32.NewProc("IsWindowVisible")

	pCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	pDeleteObject     = gdi32.NewProc("DeleteObject")
	pSelectObject     = gdi32.NewProc("SelectObject")
	pSetBkMode        = gdi32.NewProc("SetBkMode")
	pSetTextColor     = gdi32.NewProc("SetTextColor")
	pTextOutW         = gdi32.NewProc("TextOutW")
	pCreateFontW      = gdi32.NewProc("CreateFontW")
	pGetTextExtent    = gdi32.NewProc("GetTextExtentPoint32W")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	pCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	pSetWindowRgn       = user32.NewProc("SetWindowRgn")

	pSetDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForWindow    = user32.NewProc("GetDpiForWindow")
	pSetWindowPos       = user32.NewProc("SetWindowPos")

	pSetWindowDisplayAffinity = user32.NewProc("SetWindowDisplayAffinity")
	pTrackMouseEvent          = user32.NewProc("TrackMouseEvent")
)

const (
	wmDestroy          = 0x0002
	wmPaint            = 0x000F
	wmClose            = 0x0010
	wmNCHitTest        = 0x0084
	wmWindowPosChanging = 0x0046
	wmExitSizeMove     = 0x0232
	wmDpiChanged       = 0x02E0
	swpNoActivate      = 0x0010
	wmApp              = 0x8000
	wmAppRepaint       = wmApp + 1
	wmAppTray          = wmApp + 2
	wmAppBalloon       = wmApp + 3

	wsPopup        = 0x80000000
	wsExToolWindow = 0x00000080

	htClient  = 1
	htCaption = 2

	wmLButtonDown = 0x0201
	wmMouseLeave  = 0x02A3
	tmeLeave      = 0x0002

	// SetWindowDisplayAffinity
	wdaNone               = 0
	wdaMonitor            = 1    // pre-Win10-2004 fallback: black box in captures
	wdaExcludeFromCapture = 0x11 // invisible in captures, visible on the monitor

	barH = 26 // hover tab height (96-dpi units)

	swHide = 0
	swShow = 5

	hwndBottom    = 1
	swpNoZOrder   = 0x0004
	spiGetWorkArea = 0x0030

	idcArrow       = 32512
	idiApplication = 32512

	// COLORREF is 0x00BBGGRR
	colorWhite  = 0x00FFFFFF
	colorBlack  = 0x001F1A17 // near-black ink
	colorGray   = 0x0080726B // #6B7280
	colorLight  = 0x00DBD5D1 // #D1D5DB border
	colorGreen  = 0x004AA316 // #16A34A
	colorAccent = 0x00EB6325 // #2563EB blue
	colorRed    = 0x002626DC // #DC2626
	transparent = 1

	winW = 320
	winH = 620

	// tray
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4
	nifInfo    = 0x10
	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	niifInfo   = 1

	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205

	mfString       = 0
	tpmReturnCmd   = 0x0100
	menuShowHide   = 1
	menuOpenFolder = 2
	menuQuit       = 3
)

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background syscall.Handle
	menuName, className                *uint16
	iconSm                             syscall.Handle
}

type paintStruct struct {
	hdc         syscall.Handle
	erase       int32
	rcPaint     rect
	restore     int32
	incUpdate   int32
	rgbReserved [32]byte
}

type rect struct{ left, top, right, bottom int32 }

type point struct{ x, y int32 }

type msg struct {
	hwnd    syscall.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type size struct{ cx, cy int32 }

type windowPos struct {
	hwnd, hwndInsertAfter syscall.Handle
	x, y, cx, cy          int32
	flags                 uint32
}

type notifyIconData struct {
	CbSize           uint32
	HWnd             syscall.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            syscall.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     syscall.Handle
}

var (
	gApp       *App
	gHwnd      syscall.Handle
	whiteBrush syscall.Handle
	blackBrush syscall.Handle
	frameBrush syscall.Handle
	fontTitle  syscall.Handle
	fontSmall  syscall.Handle
	fontStatus syscall.Handle
	fontBrand  syscall.Handle
	trayIcon   notifyIconData

	balloonMu   sync.Mutex
	balloonText string

	gDpi int32 = 96

	hoverBar   bool // mouse is over the top tab area
	hideFromTV bool // window excluded from screen capture / casting
)

type trackMouseEventT struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   syscall.Handle
	dwHoverTime uint32
}

// sc scales a 96-dpi design value to the window's current DPI.
func sc(v int32) int32 { return v * gDpi / 96 }

func makeFonts() {
	for _, f := range []syscall.Handle{fontTitle, fontSmall, fontStatus, fontBrand} {
		if f != 0 {
			pDeleteObject.Call(uintptr(f))
		}
	}
	fontTitle = makeFont(sc(-20), 700)
	fontSmall = makeFont(sc(-12), 400)
	fontStatus = makeFont(sc(-15), 600)
	fontBrand = makeFont(sc(-11), 700)
}

func applyRegion(hwnd syscall.Handle) {
	rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, uintptr(sc(winW)+1), uintptr(sc(winH)+1), uintptr(sc(18)), uintptr(sc(18)))
	pSetWindowRgn.Call(uintptr(hwnd), rgn, 1) // system owns rgn after this
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	n := copy(dst, u)
	if n == len(dst) {
		dst[len(dst)-1] = 0
	}
}

func makeFont(h int32, weight int32) syscall.Handle {
	f, _, _ := pCreateFontW.Call(uintptr(h), 0, 0, 0, uintptr(weight), 0, 0, 0,
		0, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 0, uintptr(unsafe.Pointer(utf16("Segoe UI"))))
	return syscall.Handle(f)
}

func textCentered(hdc syscall.Handle, font syscall.Handle, color uintptr, y int32, s string) {
	u, _ := syscall.UTF16FromString(s)
	n := len(u) - 1
	pSelectObject.Call(uintptr(hdc), uintptr(font))
	pSetTextColor.Call(uintptr(hdc), color)
	var sz size
	pGetTextExtent.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u[0])), uintptr(n), uintptr(unsafe.Pointer(&sz)))
	x := (sc(winW) - sz.cx) / 2
	if x < 8 {
		x = 8
	}
	pTextOutW.Call(uintptr(hdc), uintptr(x), uintptr(y), uintptr(unsafe.Pointer(&u[0])), uintptr(n))
}

// drawQR renders the bitmap centered at the given width; returns the bottom y.
func drawQR(hdc uintptr, bitmap [][]bool, target, oy int32) int32 {
	n := int32(len(bitmap))
	if n == 0 {
		return oy
	}
	px := target / n
	if px < 1 {
		px = 1
	}
	qsz := px * n
	ox := (sc(winW) - qsz) / 2
	for y := int32(0); y < n; y++ {
		for x := int32(0); x < n; x++ {
			if bitmap[y][x] {
				r := rect{ox + x*px, oy + y*px, ox + (x+1)*px, oy + (y+1)*px}
				pFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), uintptr(blackBrush))
			}
		}
	}
	return oy + qsz
}

func paint(hwnd syscall.Handle) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	var rc rect
	pGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), uintptr(whiteBrush))
	pFrameRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), uintptr(frameBrush))
	pSetBkMode.Call(hdc, transparent)

	bitmap, wifiBitmap, urlStr, status, pcName, wifiSSID := gApp.Snapshot()

	textCentered(syscall.Handle(hdc), fontBrand, colorAccent, sc(14), "C L A S S D R O P")
	textCentered(syscall.Handle(hdc), fontTitle, colorBlack, sc(34), pcName)
	textCentered(syscall.Handle(hdc), fontSmall, colorGray, sc(66), "Scan with your phone camera to send files")

	// everyday QR big and first
	y := drawQR(hdc, bitmap, sc(250), sc(92)) + sc(10)
	textCentered(syscall.Handle(hdc), fontSmall, colorGray, y, urlStr)

	statusColor := uintptr(colorBlack)
	if len(status) > 0 && status[len(status)-1] == 0x93 { // ends with ✓ (last utf8 byte)
		statusColor = colorGreen
	} else if strings.Contains(status, "off (") || strings.Contains(status, "failed") || strings.Contains(status, "Error") {
		statusColor = colorRed
	}
	textCentered(syscall.Handle(hdc), fontStatus, statusColor, y+sc(24), status)
	y += sc(58)

	// separator
	sep := rect{sc(28), y, sc(winW - 28), y + 1}
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&sep)), uintptr(frameBrush))

	// first-timers: smaller join QR below
	if wifiBitmap != nil {
		textCentered(syscall.Handle(hdc), fontSmall, colorGray, y+sc(12), "First time? Join Wi-Fi: "+wifiSSID)
		drawQR(hdc, wifiBitmap, sc(150), y+sc(34))
	}

	// top tab: appears on hover, stays while hidden-from-capture so state is visible
	if hoverBar || hideFromTV {
		bar := rect{1, 1, sc(winW) - 1, sc(barH)}
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&bar)), uintptr(frameBrush))
		label, color := "Shown in screen share — click to hide", uintptr(colorBlack)
		if hideFromTV {
			label, color = "Hidden from screen share — click to show", uintptr(colorAccent)
		}
		textCentered(syscall.Handle(hdc), fontBrand, color, sc(7), label)
	}
}

// applyCaptureAffinity makes the window (in)visible to screen capture, screen
// share and most casting. A mirrored HDMI output is GPU-level and unaffected.
func applyCaptureAffinity(hwnd syscall.Handle) {
	if !hideFromTV {
		pSetWindowDisplayAffinity.Call(uintptr(hwnd), wdaNone)
		return
	}
	if r, _, _ := pSetWindowDisplayAffinity.Call(uintptr(hwnd), wdaExcludeFromCapture); r == 0 {
		pSetWindowDisplayAffinity.Call(uintptr(hwnd), wdaMonitor)
	}
}

// ---- tray ----

func trayAdd(hwnd syscall.Handle) {
	trayIcon.CbSize = uint32(unsafe.Sizeof(trayIcon))
	trayIcon.HWnd = hwnd
	trayIcon.UID = 1
	trayIcon.UFlags = nifMessage | nifIcon | nifTip
	trayIcon.UCallbackMessage = wmAppTray
	icon, _, _ := pLoadIconW.Call(0, idiApplication)
	trayIcon.HIcon = syscall.Handle(icon)
	copyUTF16(trayIcon.SzTip[:], "ClassDrop — scan QR to send files")
	pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&trayIcon)))
}

func trayBalloon(text string) {
	trayIcon.UFlags = nifMessage | nifIcon | nifTip | nifInfo
	trayIcon.DwInfoFlags = niifInfo
	copyUTF16(trayIcon.SzInfoTitle[:], "ClassDrop")
	copyUTF16(trayIcon.SzInfo[:], text)
	pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&trayIcon)))
}

func trayMenu(hwnd syscall.Handle) {
	menu, _, _ := pCreatePopupMenu.Call()
	vis, _, _ := pIsWindowVisible.Call(uintptr(hwnd))
	showLabel := "Show QR"
	if vis != 0 {
		showLabel = "Hide QR"
	}
	pAppendMenuW.Call(menu, mfString, menuShowHide, uintptr(unsafe.Pointer(utf16(showLabel))))
	pAppendMenuW.Call(menu, mfString, menuOpenFolder, uintptr(unsafe.Pointer(utf16("Open received files"))))
	pAppendMenuW.Call(menu, mfString, menuQuit, uintptr(unsafe.Pointer(utf16("Quit ClassDrop"))))
	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWnd.Call(uintptr(hwnd)) // required or the menu won't dismiss
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmReturnCmd, uintptr(pt.x), uintptr(pt.y), 0, uintptr(hwnd), 0)
	pDestroyMenu.Call(menu)
	switch cmd {
	case menuShowHide:
		if vis != 0 {
			pShowWindow.Call(uintptr(hwnd), swHide)
		} else {
			pShowWindow.Call(uintptr(hwnd), swShow)
		}
	case menuOpenFolder:
		revealFile(gApp.recvDir)
	case menuQuit:
		pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&trayIcon)))
		pPostQuitMessage.Call(0)
	}
}

// ---- position persistence ----

type winConfig struct {
	X, Y int32
	// Network: optional. Wi-Fi name students should join when the hotspot is
	// unavailable (the PC can't know which SSID reaches its LAN). Teacher-set.
	Network string `json:"network,omitempty"`
	// Name: optional display name for this PC, e.g. a room number.
	Name string `json:"name,omitempty"`
	// KeepDays: optional. Delete received files older than this many days.
	KeepDays int `json:"keepDays,omitempty"`
	// HideFromTV: exclude the widget from screen capture / casting (hover tab toggle).
	HideFromTV bool `json:"hideFromTV,omitempty"`
}

func configPath() string {
	dir, _ := os.UserConfigDir() // %APPDATA%
	return filepath.Join(dir, "ClassDrop", "config.json")
}

func readConfig() winConfig {
	var c winConfig
	if b, err := os.ReadFile(configPath()); err == nil {
		json.Unmarshal(b, &c)
	}
	return c
}

func configuredNetwork() string { return readConfig().Network }
func configuredName() string    { return readConfig().Name }
func configKeepDays() int       { return readConfig().KeepDays }

func loadPos() (int32, int32) {
	// default: bottom-right of the primary work area
	var wa rect
	pSysParamsInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	w, h := sc(winW), sc(winH)
	x, y := wa.right-w-16, wa.bottom-h-16
	c := readConfig()
	// clamp: keep at least a corner reachable
	if c.X != 0 || c.Y != 0 {
		if c.X > wa.left-w+60 && c.X < wa.right-60 && c.Y > wa.top-60 && c.Y < wa.bottom-60 {
			x, y = c.X, c.Y
		}
	}
	if y < wa.top {
		y = wa.top
	}
	return x, y
}

func writeConfig(c winConfig) {
	b, _ := json.Marshal(c)
	os.MkdirAll(filepath.Dir(configPath()), 0o755)
	os.WriteFile(configPath(), b, 0o644)
}

func savePos(hwnd syscall.Handle) {
	var r rect
	pGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
	c := readConfig() // preserve teacher-set fields like network
	c.X, c.Y = r.left, r.top
	writeConfig(c)
}

func saveHideFromTV(v bool) {
	c := readConfig()
	c.HideFromTV = v
	writeConfig(c)
}

// ---- window proc ----

func wndProc(hwnd syscall.Handle, m uint32, w, l uintptr) uintptr {
	switch m {
	case wmPaint:
		paint(hwnd)
		return 0
	case wmNCHitTest:
		// top band is a clickable tab; the rest of the surface drags the widget
		var wr rect
		pGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&wr)))
		my := int32(int16((l >> 16) & 0xFFFF)) // screen y, signed per GET_Y_LPARAM
		in := my-wr.top < sc(barH) && my >= wr.top
		if in != hoverBar {
			hoverBar = in
			pInvalidateRect.Call(uintptr(hwnd), 0, 1)
		}
		if in {
			tme := trackMouseEventT{cbSize: uint32(unsafe.Sizeof(trackMouseEventT{})), dwFlags: tmeLeave, hwndTrack: hwnd}
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			return htClient
		}
		return htCaption
	case wmMouseLeave:
		if hoverBar {
			hoverBar = false
			pInvalidateRect.Call(uintptr(hwnd), 0, 1)
		}
		return 0
	case wmLButtonDown:
		if int32(int16((l>>16)&0xFFFF)) < sc(barH) { // client y
			hideFromTV = !hideFromTV
			applyCaptureAffinity(hwnd)
			saveHideFromTV(hideFromTV)
			pInvalidateRect.Call(uintptr(hwnd), 0, 1)
		}
		return 0
	case wmWindowPosChanging:
		// stay glued to the bottom of the z-order: never covers PowerPoint
		wp := (*windowPos)(unsafe.Pointer(l))
		wp.hwndInsertAfter = hwndBottom
		wp.flags &^= swpNoZOrder
		return 0
	case wmExitSizeMove:
		savePos(hwnd)
		return 0
	case wmDpiChanged:
		gDpi = int32(w & 0xFFFF)
		makeFonts()
		sug := (*rect)(unsafe.Pointer(l))
		pSetWindowPos.Call(uintptr(hwnd), 0, uintptr(sug.left), uintptr(sug.top),
			uintptr(sc(winW)), uintptr(sc(winH)), swpNoActivate)
		applyRegion(hwnd)
		pInvalidateRect.Call(uintptr(hwnd), 0, 1)
		return 0
	case wmAppRepaint:
		pInvalidateRect.Call(uintptr(hwnd), 0, 1)
		return 0
	case wmAppBalloon:
		balloonMu.Lock()
		t := balloonText
		balloonMu.Unlock()
		trayBalloon(t)
		return 0
	case wmAppTray:
		switch l & 0xFFFF {
		case wmRButtonUp:
			trayMenu(hwnd)
		case wmLButtonDblClk:
			pShowWindow.Call(uintptr(hwnd), swShow)
		}
		return 0
	case wmClose:
		// closing hides to tray; Quit lives in the tray menu
		pShowWindow.Call(uintptr(hwnd), swHide)
		return 0
	case wmDestroy:
		pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&trayIcon)))
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(uintptr(hwnd), uintptr(m), w, l)
	return r
}

// RunUI creates the QR widget + tray icon and blocks in the message loop.
func RunUI(app *App) {
	runtime.LockOSThread()
	gApp = app

	// crisp per-monitor rendering (no-op before Win10 1703; Windows then stretches us)
	pSetDpiAwarenessCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)

	hInst, _, _ := pGetModuleHandleW.Call(0)
	cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
	wb, _, _ := pCreateSolidBrush.Call(colorWhite)
	bb, _, _ := pCreateSolidBrush.Call(colorBlack)
	fb, _, _ := pCreateSolidBrush.Call(colorLight)
	whiteBrush, blackBrush, frameBrush = syscall.Handle(wb), syscall.Handle(bb), syscall.Handle(fb)
	makeFonts()

	cls := wndClassEx{
		size:       uint32(unsafe.Sizeof(wndClassEx{})),
		wndProc:    syscall.NewCallback(wndProc),
		instance:   syscall.Handle(hInst),
		cursor:     syscall.Handle(cursor),
		background: whiteBrush,
		className:  utf16("ClassDropQR"),
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&cls)))

	x, y := loadPos()
	hwnd, _, _ := pCreateWindowExW.Call(wsExToolWindow,
		uintptr(unsafe.Pointer(utf16("ClassDropQR"))),
		uintptr(unsafe.Pointer(utf16("ClassDrop"))),
		wsPopup,
		uintptr(x), uintptr(y), uintptr(sc(winW)), uintptr(sc(winH)),
		0, 0, hInst, 0)
	gHwnd = syscall.Handle(hwnd)

	// adopt the monitor's real DPI, then size/round/font accordingly
	if d, _, _ := pGetDpiForWindow.Call(uintptr(gHwnd)); d >= 96 {
		gDpi = int32(d)
	}
	makeFonts()
	x, y = loadPos() // recompute default corner with the real DPI
	pSetWindowPos.Call(uintptr(gHwnd), 0, uintptr(x), uintptr(y),
		uintptr(sc(winW)), uintptr(sc(winH)), swpNoActivate)
	applyRegion(gHwnd)
	hideFromTV = readConfig().HideFromTV
	if hideFromTV {
		applyCaptureAffinity(gHwnd)
	}

	app.onChange = func() {
		if gHwnd != 0 {
			pPostMessageW.Call(uintptr(gHwnd), wmAppRepaint, 0, 0)
		}
	}
	notify = func(title, text string) {
		balloonMu.Lock()
		balloonText = text
		balloonMu.Unlock()
		if gHwnd != 0 {
			pPostMessageW.Call(uintptr(gHwnd), wmAppBalloon, 0, 0)
		}
	}

	trayAdd(gHwnd)
	pShowWindow.Call(hwnd, swShow)
	pUpdateWindow.Call(hwnd)

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	pDeleteObject.Call(uintptr(whiteBrush))
	pDeleteObject.Call(uintptr(blackBrush))
	pDeleteObject.Call(uintptr(frameBrush))
	os.Exit(0)
}
