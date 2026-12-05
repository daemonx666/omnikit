//go:build windows

package capturetools

import (
	"errors"
	"image"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")

	pGetSystemMetrics             = user32.NewProc("GetSystemMetrics")
	pGetDC                        = user32.NewProc("GetDC")
	pReleaseDC                    = user32.NewProc("ReleaseDC")
	pSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	pCreateCompatibleDC           = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection             = gdi32.NewProc("CreateDIBSection")
	pSelectObject                 = gdi32.NewProc("SelectObject")
	pBitBlt                       = gdi32.NewProc("BitBlt")
	pDeleteObject                 = gdi32.NewProc("DeleteObject")
	pDeleteDC                     = gdi32.NewProc("DeleteDC")
)

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	srcCopy      = 0x00CC0020
	captureBlt   = 0x40000000 // include layered (transparent) windows
	biRGB        = 0
	dibRGBColors = 0
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is (HANDLE)-4.
	dpiPerMonitorV2 = ^uintptr(3)
)

type bitmapInfoHeader struct {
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

func newSystem() system {
	return system{goos: "windows", supported: true, overlay: true, grabScreen: grabVirtualScreen}
}

// physicalToDip converts the virtual screen from physical pixels to the DIPs Wails window bounds use.
func physicalToDip(r image.Rectangle) *application.Rect {
	d := application.PhysicalToDipRect(application.Rect{X: r.Min.X, Y: r.Min.Y, Width: r.Dx(), Height: r.Dy()})
	return &d
}

// grabVirtualScreen captures every monitor into one image with GDI. The thread
// is made per-monitor DPI aware first so coordinates and pixels are physical.
func grabVirtualScreen() (*image.RGBA, image.Rectangle, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if pSetThreadDpiAwarenessContext.Find() == nil {
		old, _, _ := pSetThreadDpiAwarenessContext.Call(dpiPerMonitorV2)
		if old != 0 {
			defer pSetThreadDpiAwarenessContext.Call(old)
		}
	}
	x, _, _ := pGetSystemMetrics.Call(smXVirtualScreen)
	y, _, _ := pGetSystemMetrics.Call(smYVirtualScreen)
	w, _, _ := pGetSystemMetrics.Call(smCXVirtualScreen)
	h, _, _ := pGetSystemMetrics.Call(smCYVirtualScreen)
	vx, vy, vw, vh := int32(x), int32(y), int(int32(w)), int(int32(h))
	if vw <= 0 || vh <= 0 {
		return nil, image.Rectangle{}, errors.New("cannot read the screen size")
	}
	screen, _, _ := pGetDC.Call(0)
	if screen == 0 {
		return nil, image.Rectangle{}, errors.New("GetDC failed")
	}
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil, image.Rectangle{}, errors.New("CreateCompatibleDC failed")
	}
	defer pDeleteDC.Call(mem)
	hdr := bitmapInfoHeader{Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(vw), Height: -int32(vh), Planes: 1, BitCount: 32, Compression: biRGB}
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(screen, uintptr(unsafe.Pointer(&hdr)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil, image.Rectangle{}, errors.New("CreateDIBSection failed")
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(mem, bmp)
	defer pSelectObject.Call(mem, old)
	ok, _, _ := pBitBlt.Call(mem, 0, 0, uintptr(vw), uintptr(vh), screen, uintptr(uint32(vx)), uintptr(uint32(vy)), srcCopy|captureBlt)
	if ok == 0 {
		return nil, image.Rectangle{}, errors.New("BitBlt failed")
	}
	src := unsafe.Slice((*byte)(bits), vw*vh*4)
	img := image.NewRGBA(image.Rect(0, 0, vw, vh))
	bgraToRGBA(img.Pix, src)
	return img, image.Rect(int(vx), int(vy), int(vx)+vw, int(vy)+vh), nil
}
