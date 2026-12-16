//go:build windows

package app

import (
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var procDwmSetWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

const (
	dwmwaBorderColor = 34
	dwmColorNone     = 0xFFFFFFFE
)

// applyWindowBorder removes the 1px border DWM draws around a window on
// Windows 11, so the content reaches the window's edges as with mpv's
// border=no. The shadow, rounded corners, resize edges and system window
// controls stay. Older Windows versions ignore the attribute.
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
}
