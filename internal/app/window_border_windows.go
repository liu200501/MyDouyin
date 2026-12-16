//go:build windows

package app

import (
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var procDwmSetWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

const (
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmColorNone                = 0xFFFFFFFE
	dwmwcpDoNotRound            = 1
)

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
}
