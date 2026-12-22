//go:build windows

package app

import (
	"errors"
	"image"
	"image/jpeg"
	"runtime"
	"syscall"
	"unsafe"

	"bytes"

	"golang.org/x/sys/windows"
)

var (
	ole32   = windows.NewLazySystemDLL("ole32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	user32  = windows.NewLazySystemDLL("user32.dll")

	procCoInitializeEx = ole32.NewProc("CoInitializeEx")
	procCoUninitialize = ole32.NewProc("CoUninitialize")
	procSHCreateItem   = shell32.NewProc("SHCreateItemFromParsingName")
	procGetDC          = user32.NewProc("GetDC")
	procReleaseDC      = user32.NewProc("ReleaseDC")
	procGetObjectW     = gdi32.NewProc("GetObjectW")
	procGetDIBits      = gdi32.NewProc("GetDIBits")
	procDeleteObject   = gdi32.NewProc("DeleteObject")
)

var iidShellItemImageFactory = windows.GUID{
	Data1: 0xbcc18b79, Data2: 0xba16, Data3: 0x442f,
	Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b},
}

type winSize struct{ cx, cy int32 }

type winBitmap struct {
	Type       int32
	Width      int32
	Height     int32
	WidthBytes int32
	Planes     uint16
	BitsPixel  uint16
	Bits       uintptr
}

type winBitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(index)*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, 1+len(args))
	all = append(all, obj)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func nativeLocalThumbnail(path string, size int) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, 2)
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	} else if uint32(hr) != 0x80010106 {
		return nil, errors.New("CoInitializeEx failed")
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var obj uintptr
	hr, _, _ = procSHCreateItem.Call(uintptr(unsafe.Pointer(p)), 0,
		uintptr(unsafe.Pointer(&iidShellItemImageFactory)), uintptr(unsafe.Pointer(&obj)))
	if hr != 0 || obj == 0 {
		return nil, errors.New("SHCreateItemFromParsingName failed")
	}
	defer comCall(obj, 2)
	sz := winSize{int32(size), int32(size)}
	var hbm uintptr
	hr = comCall(obj, 3, uintptr(unsafe.Pointer(&sz)), 0x9, uintptr(unsafe.Pointer(&hbm)))
	if hr != 0 || hbm == 0 {
		return nil, errors.New("IShellItemImageFactory.GetImage failed")
	}
	defer procDeleteObject.Call(hbm)
	return bitmapToJPEG(hbm)
}

func bitmapToJPEG(hbm uintptr) ([]byte, error) {
	var bm winBitmap
	r, _, _ := procGetObjectW.Call(hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	if r == 0 || bm.Width <= 0 || bm.Height <= 0 {
		return nil, errors.New("GetObjectW failed")
	}
	w, h := int(bm.Width), int(bm.Height)
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return nil, errors.New("GetDC failed")
	}
	defer procReleaseDC.Call(0, hdc)
	bi := winBitmapInfoHeader{Size: 40, Width: int32(w), Height: int32(h), Planes: 1, BitCount: 32}
	buf := make([]byte, w*h*4)
	lines, _, _ := procGetDIBits.Call(hdc, hbm, 0, uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if lines == 0 {
		return nil, errors.New("GetDIBits failed")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		src := (h - 1 - y) * w * 4
		dst := y * img.Stride
		for x := range w {
			s := src + x*4
			d := dst + x*4
			img.Pix[d], img.Pix[d+1], img.Pix[d+2], img.Pix[d+3] = buf[s+2], buf[s+1], buf[s], 255
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
