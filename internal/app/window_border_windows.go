//go:build windows

package app

import (
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	procDwmSetWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	procSetWindowLongPtrW     = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowLongPtrW")
	procCallWindowProcW       = windows.NewLazySystemDLL("user32.dll").NewProc("CallWindowProcW")
	procGetWindowLongPtrW     = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowLongPtrW")
	procIsZoomed              = windows.NewLazySystemDLL("user32.dll").NewProc("IsZoomed")
)

const (
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmColorNone                = 0xFFFFFFFE
	dwmwcpDoNotRound            = 1

	gwlStyle       = ^uintptr(15) // -16
	gwlpWndProc    = ^uintptr(3)  // -4
	wsThickFrame   = 0x00040000
	wmNCCalcSize   = 0x0083
	windowBorderPx = 1
)

var (
	windowClientAreaOldProc uintptr
	windowClientAreaHooked  uintptr
	windowClientAreaProcPtr = syscall.NewCallback(windowClientAreaProc)
)

// windowClientAreaProc gives a frameless resizable Windows 11 window the whole
// window rectangle as its client area. DefWindowProc keeps one invisible pixel
// of left, right and bottom resize border; with DWM's border removed and the
// corners square, that pixel showed as a transparent gap around the content.
func windowClientAreaProc(hwnd, msg, wp, lp uintptr) uintptr {
	r, _, _ := procCallWindowProcW.Call(windowClientAreaOldProc, hwnd, msg, wp, lp)
	if msg == wmNCCalcSize && wp != 0 && lp != 0 && windowClientAreaHooked == hwnd {
		if zoomed, _, _ := procIsZoomed.Call(hwnd); zoomed == 0 {
			if style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle); uintptr(style)&wsThickFrame != 0 {
				p := (*struct{ Left, Top, Right, Bottom int32 })(unsafe.Pointer(lp))
				p.Left -= windowBorderPx
				p.Right += windowBorderPx
				p.Bottom += windowBorderPx
			}
		}
	}
	return r
}

// hookWindowClientArea installs windowClientAreaProc once on w, on Windows 11
// where mygo leaves the resize border pixel to DWM instead of its content.
func hookWindowClientArea(hwnd uintptr) {
	if hwnd == 0 || windowClientAreaHooked == hwnd || windows.RtlGetVersion().BuildNumber < 22000 {
		return
	}
	old, _, _ := procSetWindowLongPtrW.Call(hwnd, gwlpWndProc, windowClientAreaProcPtr)
	if old == 0 {
		return
	}
	windowClientAreaOldProc = old
	windowClientAreaHooked = hwnd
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
	hookWindowClientArea(hwnd)
}
