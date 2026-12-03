//go:build windows

package main

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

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
	pLoadCursorW      = user32.NewProc("LoadCursorW")
	pShowWindow       = user32.NewProc("ShowWindow")
	pUpdateWindow     = user32.NewProc("UpdateWindow")
	pGetClientRect    = user32.NewProc("GetClientRect")

	pCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	pDeleteObject     = gdi32.NewProc("DeleteObject")
	pSelectObject     = gdi32.NewProc("SelectObject")
	pSetBkMode        = gdi32.NewProc("SetBkMode")
	pSetTextColor     = gdi32.NewProc("SetTextColor")
	pTextOutW         = gdi32.NewProc("TextOutW")
	pCreateFontW      = gdi32.NewProc("CreateFontW")
	pGetTextExtent    = gdi32.NewProc("GetTextExtentPoint32W")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy  = 0x0002
	wmPaint    = 0x000F
	wmApp      = 0x8000
	wsVisible  = 0x10000000
	wsCaption  = 0x00C00000
	wsSysMenu  = 0x00080000
	wsMinimize = 0x00020000
	idcArrow   = 32512
	colorWhite = 0x00FFFFFF
	colorBlack = 0x00000000
	colorGray  = 0x00505050
	colorGreen = 0x00227722
	transparent = 1
	winW       = 380
	winH       = 700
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

type msg struct {
	hwnd    syscall.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

type size struct{ cx, cy int32 }

var (
	gApp       *App
	gHwnd      syscall.Handle
	whiteBrush syscall.Handle
	blackBrush syscall.Handle
	fontTitle  syscall.Handle
	fontSmall  syscall.Handle
	fontStatus syscall.Handle
)

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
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
	x := (int32(winW) - sz.cx) / 2
	if x < 8 {
		x = 8
	}
	pTextOutW.Call(uintptr(hdc), uintptr(x), uintptr(y), uintptr(unsafe.Pointer(&u[0])), uintptr(n))
}

func paint(hwnd syscall.Handle) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	var rc rect
	pGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), uintptr(whiteBrush))
	pSetBkMode.Call(hdc, transparent)

	bitmap, wifiBitmap, urlStr, status, pcName, wifiSSID := gApp.Snapshot()

	textCentered(syscall.Handle(hdc), fontTitle, colorBlack, 12, pcName)

	y := int32(48)
	if wifiBitmap != nil {
		textCentered(syscall.Handle(hdc), fontStatus, colorBlack, y, "1 · Join Wi-Fi: "+wifiSSID)
		y = drawQR(hdc, wifiBitmap, 230, y+26) + 14
		textCentered(syscall.Handle(hdc), fontStatus, colorBlack, y, "2 · Scan to send files")
		y = drawQR(hdc, bitmap, 230, y+26) + 10
	} else {
		textCentered(syscall.Handle(hdc), fontSmall, colorGray, y, "Scan to send files to this computer")
		y = drawQR(hdc, bitmap, 300, y+28) + 14
	}
	textCentered(syscall.Handle(hdc), fontSmall, colorGray, y, urlStr)
	statusColor := uintptr(colorBlack)
	if len(status) > 0 && status[len(status)-1] == 0x93 { // ends with ✓ (last utf8 byte)
		statusColor = colorGreen
	}
	textCentered(syscall.Handle(hdc), fontStatus, statusColor, y+26, status)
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
	ox := (int32(winW) - qsz) / 2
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

func wndProc(hwnd syscall.Handle, m uint32, w, l uintptr) uintptr {
	switch m {
	case wmPaint:
		paint(hwnd)
		return 0
	case wmApp + 1:
		pInvalidateRect.Call(uintptr(hwnd), 0, 1)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(uintptr(hwnd), uintptr(m), w, l)
	return r
}

// RunUI creates the QR window and blocks in the message loop until closed.
func RunUI(app *App) {
	runtime.LockOSThread()
	gApp = app

	hInst, _, _ := pGetModuleHandleW.Call(0)
	cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
	wb, _, _ := pCreateSolidBrush.Call(colorWhite)
	bb, _, _ := pCreateSolidBrush.Call(colorBlack)
	whiteBrush, blackBrush = syscall.Handle(wb), syscall.Handle(bb)
	fontTitle = makeFont(-20, 600)
	fontSmall = makeFont(-13, 400)
	fontStatus = makeFont(-15, 600)

	cls := wndClassEx{
		size:       uint32(unsafe.Sizeof(wndClassEx{})),
		wndProc:    syscall.NewCallback(wndProc),
		instance:   syscall.Handle(hInst),
		cursor:     syscall.Handle(cursor),
		background: whiteBrush,
		className:  utf16("ClassDropQR"),
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&cls)))

	hwnd, _, _ := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16("ClassDropQR"))),
		uintptr(unsafe.Pointer(utf16("ClassDrop"))),
		wsCaption|wsSysMenu|wsMinimize,
		100, 100, winW, winH,
		0, 0, hInst, 0)
	gHwnd = syscall.Handle(hwnd)

	app.onChange = func() {
		if gHwnd != 0 {
			pPostMessageW.Call(uintptr(gHwnd), wmApp+1, 0, 0)
		}
	}

	pShowWindow.Call(hwnd, 5 /*SW_SHOW*/)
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
	os.Exit(0)
}
