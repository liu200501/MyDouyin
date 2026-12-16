//go:build windows

package app

import (
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	procDwmSetWindowAttribute  = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	procDwmGetWindowAttribute  = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
	procSetWindowLongPtrW      = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowLongPtrW")
	procCallWindowProcW        = windows.NewLazySystemDLL("user32.dll").NewProc("CallWindowProcW")
	procGetWindowLongPtrW      = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowLongPtrW")
	procIsZoomed               = windows.NewLazySystemDLL("user32.dll").NewProc("IsZoomed")
	procGetWindowRect          = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowRect")
	procScreenToClient         = windows.NewLazySystemDLL("user32.dll").NewProc("ScreenToClient")
	procGetClientRect          = windows.NewLazySystemDLL("user32.dll").NewProc("GetClientRect")
	procSetWindowPosW          = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowPos")
	procWinSendMessageW        = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageW")
	procFindWindowExW          = windows.NewLazySystemDLL("user32.dll").NewProc("FindWindowExW")
	procGetDpiForWindow        = windows.NewLazySystemDLL("user32.dll").NewProc("GetDpiForWindow")
	procGetSystemMetricsForDpi = windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetricsForDpi")
	procLoadCursorW            = windows.NewLazySystemDLL("user32.dll").NewProc("LoadCursorW")
	procSetCursor              = windows.NewLazySystemDLL("user32.dll").NewProc("SetCursor")
)

const (
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmwaExtendedFrameBounds    = 9
	dwmColorNone                = 0xFFFFFFFE
	dwmwcpDoNotRound            = 1

	gwlStyle          = ^uintptr(15) // -16
	gwlpWndProc       = ^uintptr(3)  // -4
	wsThickFrame      = 0x00040000
	wmNCCalcSize      = 0x0083
	wmNCHitTest       = 0x0084
	wmSetCursor       = 0x0020
	wmNCLButtonDown   = 0x00A1
	wmNCLButtonDblClk = 0x00A3

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020

	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17

	smCyFrame        = 33
	smCxPaddedBorder = 92
	resizeCornerDIPs = 16
)

type winRect struct{ Left, Top, Right, Bottom int32 }
type winPoint struct{ X, Y int32 }

var (
	windowClientAreaOldProc uintptr
	windowClientAreaHooked  uintptr
	windowClientAreaProcPtr = syscall.NewCallback(windowClientAreaProc)

	surfaceOldProc       uintptr
	surfaceHooked        uintptr
	surfaceParent        uintptr
	surfaceClientProcPtr = syscall.NewCallback(surfaceClientProc)
)

// windowClientAreaProc gives a frameless resizable Windows 11 window the
// visible frame as its client area. DefWindowProc keeps the resize border
// inside the window rectangle, which DWM hides outside the visible frame;
// with DWM's border removed and the corners square, the difference showed as
// a transparent gap. The gap depends on the display's DPI (2px at 125%), so
// the client rect is matched to DWM's extended frame bounds rather than
// moved by a fixed pixel count.
func windowClientAreaProc(hwnd, msg, wp, lp uintptr) uintptr {
	var proposed winRect
	adjust := msg == wmNCCalcSize && wp != 0 && lp != 0 && windowClientAreaHooked == hwnd
	if adjust {
		proposed = *(*winRect)(unsafe.Pointer(lp))
	}
	r, _, _ := procCallWindowProcW.Call(windowClientAreaOldProc, hwnd, msg, wp, lp)
	if adjust {
		if zoomed, _, _ := procIsZoomed.Call(hwnd); zoomed == 0 {
			if style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle); uintptr(style)&wsThickFrame != 0 {
				l, t, rt, b := windowVisibleInsets(hwnd)
				p := (*winRect)(unsafe.Pointer(lp))
				p.Left = proposed.Left + l
				p.Top = proposed.Top + t
				p.Right = proposed.Right - rt
				p.Bottom = proposed.Bottom - b
			}
		}
	}
	return r
}

// windowVisibleInsets returns how far DWM's extended frame bounds sit inside
// the window rectangle on each side.
func windowVisibleInsets(hwnd uintptr) (left, top, right, bottom int32) {
	var wr, er winRect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	hr, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&er)), unsafe.Sizeof(er))
	if hr != 0 {
		return 0, 0, 0, 0
	}
	left = max(0, er.Left-wr.Left)
	top = max(0, er.Top-wr.Top)
	right = max(0, wr.Right-er.Right)
	bottom = max(0, wr.Bottom-er.Bottom)
	return left, top, right, bottom
}

// surfaceClientProc restores resizing along the window's left, right and
// bottom edges after the client area took the border pixel: the native UI
// surface fills the client, so without this its edges would be HTCLIENT.
func surfaceClientProc(hwnd, msg, wp, lp uintptr) uintptr {
	main := surfaceParent
	if main != 0 && surfaceHooked == hwnd {
		switch msg {
		case wmNCHitTest:
			if hit := windowEdgeHit(main, lp); hit != 0 {
				return hit
			}
		case wmSetCursor:
			if code := uintptr(uint16(lp)); isWindowResizeCode(code) {
				setWindowResizeCursor(code)
				return 1
			}
		case wmNCLButtonDown, wmNCLButtonDblClk:
			if isWindowResizeCode(wp) {
				r, _, _ := procWinSendMessageW.Call(main, msg, wp, lp)
				return r
			}
		}
	}
	return callWindowProc(surfaceOldProc, hwnd, msg, wp, lp)
}

func callWindowProc(old, hwnd, msg, wp, lp uintptr) uintptr {
	r, _, _ := procCallWindowProcW.Call(old, hwnd, msg, wp, lp)
	return r
}

func isWindowResizeCode(code uintptr) bool {
	switch code {
	case htLeft, htRight, htTop, htTopLeft, htTopRight, htBottom, htBottomLeft, htBottomRight:
		return true
	}
	return false
}

func setWindowResizeCursor(code uintptr) {
	var id uintptr
	switch code {
	case htLeft, htRight:
		id = 32644 // IDC_SIZEWE
	case htTop, htBottom:
		id = 32645 // IDC_SIZENS
	case htTopLeft, htBottomRight:
		id = 32642 // IDC_SIZENWSE
	case htTopRight, htBottomLeft:
		id = 32643 // IDC_SIZENESW
	default:
		return
	}
	h, _, _ := procLoadCursorW.Call(0, id)
	procSetCursor.Call(h)
}

func windowResizeBand(hwnd uintptr) int32 {
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	frame, _, _ := procGetSystemMetricsForDpi.Call(smCyFrame, dpi)
	padding, _, _ := procGetSystemMetricsForDpi.Call(smCxPaddedBorder, dpi)
	if frame+padding > 0 {
		return int32(frame + padding)
	}
	return int32(8 * dpi / 96)
}

// windowEdgeHit returns the resize hit-test code when the screen point in lp
// is in the window's edge band, or 0. It uses the client edge rather than
// the non-client border, which the surface now covers.
func windowEdgeHit(hwnd, lp uintptr) uintptr {
	if zoomed, _, _ := procIsZoomed.Call(hwnd); zoomed != 0 {
		return 0
	}
	if style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle); uintptr(style)&wsThickFrame == 0 {
		return 0
	}
	pt := winPoint{
		X: int32(int16(uint16(lp))),
		Y: int32(int16(uint16(lp >> 16))),
	}
	procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	var r winRect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := r.Right, r.Bottom
	b := windowResizeBand(hwnd)
	if w <= 0 || h <= 0 || pt.X < 0 || pt.Y < 0 || pt.X >= w || pt.Y >= h {
		return 0
	}
	left, right := pt.X < b, pt.X >= w-b
	top, bottom := pt.Y < b, pt.Y >= h-b
	switch {
	case left && top:
		return htTopLeft
	case right && top:
		return htTopRight
	case left && bottom:
		return htBottomLeft
	case right && bottom:
		return htBottomRight
	case left:
		return htLeft
	case right:
		return htRight
	case top:
		return htTop
	case bottom:
		return htBottom
	}
	return 0
}

// hookWindowClientArea installs the client-area and surface hooks once on a
// Windows 11 main window. The frame change applies the wider client area at
// once, and fitting the surface fills it before the next frame paints.
func hookWindowClientArea(hwnd uintptr) {
	if hwnd == 0 || windowClientAreaHooked == hwnd || windows.RtlGetVersion().BuildNumber < 22000 {
		return
	}
	surface := findSurfaceWindow(hwnd)
	old, _, _ := procSetWindowLongPtrW.Call(hwnd, gwlpWndProc, windowClientAreaProcPtr)
	if old == 0 {
		return
	}
	windowClientAreaOldProc = old
	windowClientAreaHooked = hwnd
	if surface != 0 {
		hookSurfaceWindow(hwnd, surface)
	}
	procSetWindowPosW.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	fitSurfaceWindow(hwnd, surface)
}

func findSurfaceWindow(hwnd uintptr) uintptr {
	cls, err := windows.UTF16PtrFromString("MyGoSurface")
	if err != nil {
		return 0
	}
	h, _, _ := procFindWindowExW.Call(hwnd, 0, uintptr(unsafe.Pointer(cls)), 0)
	return h
}

func hookSurfaceWindow(main, surface uintptr) {
	if surface == 0 || surfaceHooked == surface {
		return
	}
	old, _, _ := procSetWindowLongPtrW.Call(surface, gwlpWndProc, surfaceClientProcPtr)
	if old == 0 {
		return
	}
	surfaceOldProc = old
	surfaceParent = main
	surfaceHooked = surface
}

func fitSurfaceWindow(main, surface uintptr) {
	if surface == 0 {
		return
	}
	var r winRect
	procGetClientRect.Call(main, uintptr(unsafe.Pointer(&r)))
	if r.Right <= 0 || r.Bottom <= 0 {
		return
	}
	procSetWindowPosW.Call(surface, 0, 0, 0, uintptr(r.Right), uintptr(r.Bottom), swpNoZOrder|swpNoActivate)
}

// applyWindowBorder removes the 1px border DWM draws around a window on
// Windows 11 and keeps its corners square, so the content reaches the
// window's edges as with mpv's border=no. The shadow, resize edges and
// system window controls stay. Older Windows versions ignore the attributes.
func applyWindowBorder(w *mygo.Window) {
	if w == nil {
		return
	}
	hwnd := w.NativeHandle()
	if hwnd == 0 {
		return
	}
	color := uint32(dwmColorNone)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&color)), 4)
	pref := int32(dwmwcpDoNotRound)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&pref)), 4)
	if windowClientAreaHooked == hwnd {
		fitSurfaceWindow(hwnd, surfaceHooked)
		return
	}
	hookWindowClientArea(hwnd)
}
