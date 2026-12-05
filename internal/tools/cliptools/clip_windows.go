//go:build windows

package cliptools

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	pGetSequence           = user32.NewProc("GetClipboardSequenceNumber")
	pOpenClipboard         = user32.NewProc("OpenClipboard")
	pCloseClipboard        = user32.NewProc("CloseClipboard")
	pEmptyClipboard        = user32.NewProc("EmptyClipboard")
	pEnumFormats           = user32.NewProc("EnumClipboardFormats")
	pGetFormatName         = user32.NewProc("GetClipboardFormatNameW")
	pRegisterFormat        = user32.NewProc("RegisterClipboardFormatW")
	pGetClipboardData      = user32.NewProc("GetClipboardData")
	pSetClipboardData      = user32.NewProc("SetClipboardData")
	pIsFormatAvailable     = user32.NewProc("IsClipboardFormatAvailable")
	pGlobalSize            = kernel32.NewProc("GlobalSize")
	pGlobalLock            = kernel32.NewProc("GlobalLock")
	pGlobalUnlock          = kernel32.NewProc("GlobalUnlock")
	pGlobalAlloc           = kernel32.NewProc("GlobalAlloc")
	pGlobalFree            = kernel32.NewProc("GlobalFree")
	cfUnicodeText, cfHDrop = uint32(13), uint32(15)
	cfDIB, cfDIBV5         = uint32(8), uint32(17)
	fmtPNG                 = registerFormat("PNG")
)

// globalLock locks a movable global memory handle and returns its address.
func globalLock(h uintptr) unsafe.Pointer {
	r, _, _ := pGlobalLock.Call(h)
	return *(*unsafe.Pointer)(unsafe.Pointer(&r)) // memory owned by the system, not the Go heap
}

func globalUnlock(h uintptr) { pGlobalUnlock.Call(h) }

func registerFormat(name string) uint32 {
	p, _ := windows.UTF16PtrFromString(name)
	r, _, _ := pRegisterFormat.Call(uintptr(unsafe.Pointer(p)))
	return uint32(r)
}

type nativeClipboard struct{}

// NewNativeClipboard returns the system clipboard.
func NewNativeClipboard() Clipboard { return nativeClipboard{} }

func (nativeClipboard) Seq() int64 {
	r, _, _ := pGetSequence.Call()
	return int64(r)
}

func openClipboard() error {
	for i := 0; i < 10; i++ {
		if r, _, _ := pOpenClipboard.Call(0); r != 0 {
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	return errors.New("the clipboard is busy")
}

func closeClipboard() { pCloseClipboard.Call() }

// globalBytes copies the bytes of a clipboard memory handle.
func globalBytes(h uintptr) []byte {
	if h == 0 {
		return nil
	}
	sz, _, _ := pGlobalSize.Call(h)
	if sz == 0 {
		return nil
	}
	p := globalLock(h)
	if p == nil {
		return nil
	}
	defer globalUnlock(h)
	return bytes.Clone(unsafe.Slice((*byte)(p), int(sz)))
}

func clipData(format uint32) []byte {
	if r, _, _ := pIsFormatAvailable.Call(uintptr(format)); r == 0 {
		return nil
	}
	h, _, _ := pGetClipboardData.Call(uintptr(format))
	return globalBytes(h)
}

func foregroundApp() string {
	hwnd := windows.GetForegroundWindow()
	if hwnd == 0 {
		return ""
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 520)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(buf[:n]))
}

func (nativeClipboard) Read(images bool) (*Content, error) {
	if err := openClipboard(); err != nil {
		return nil, err
	}
	defer closeClipboard()

	var hasPNG, hasDIB bool
	for f := uint32(0); ; {
		r, _, _ := pEnumFormats.Call(uintptr(f))
		if r == 0 {
			break
		}
		f = uint32(r)
		switch {
		case f == fmtPNG:
			hasPNG = true
		case f == cfDIB || f == cfDIBV5:
			hasDIB = true
		case f >= 0xC000:
			var buf [128]uint16
			n, _, _ := pGetFormatName.Call(uintptr(f), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			switch windows.UTF16ToString(buf[:n]) {
			case "ExcludeClipboardContentFromMonitorProcessing", "Clipboard Viewer Ignore":
				return nil, nil
			case "CanIncludeInClipboardHistory":
				if d := clipData(f); len(d) >= 4 && binary.LittleEndian.Uint32(d) == 0 {
					return nil, nil
				}
			}
		}
	}

	c := &Content{}
	if d := clipData(cfHDrop); len(d) >= 20 {
		if files := parseDropFiles(d); len(files) > 0 {
			c.Kind, c.Files = KindFiles, files
		}
	}
	if c.Kind == "" {
		if d := clipData(cfUnicodeText); len(d) >= 2 {
			u := make([]uint16, 0, len(d)/2)
			for i := 0; i+1 < len(d); i += 2 {
				v := binary.LittleEndian.Uint16(d[i:])
				if v == 0 {
					break
				}
				u = append(u, v)
			}
			if len(u) > 0 {
				c.Kind, c.Text = KindText, string(utf16.Decode(u))
			}
		}
	}
	if c.Kind == "" && images {
		if hasPNG {
			if d := clipData(fmtPNG); len(d) > 0 && len(d) <= MaxImageBytes*2 {
				if _, err := png.DecodeConfig(bytes.NewReader(d)); err == nil {
					c.Kind, c.Image = KindImage, d
				}
			}
		}
		if c.Kind == "" && hasDIB {
			d := clipData(cfDIBV5)
			if d == nil {
				d = clipData(cfDIB)
			}
			if img := decodeDIB(d); img != nil {
				var b bytes.Buffer
				if png.Encode(&b, img) == nil && b.Len() <= MaxImageBytes*2 {
					c.Kind, c.Image = KindImage, b.Bytes()
				}
			}
		}
	}
	if c.Kind == "" {
		return nil, nil
	}
	c.Source = foregroundApp()
	return c, nil
}

// parseDropFiles reads a DROPFILES structure.
func parseDropFiles(d []byte) []string {
	off := int(binary.LittleEndian.Uint32(d))
	wide := binary.LittleEndian.Uint32(d[16:]) != 0
	if off < 20 || off > len(d) || !wide {
		return nil
	}
	var out []string
	var cur []uint16
	for i := off; i+1 < len(d); i += 2 {
		v := binary.LittleEndian.Uint16(d[i:])
		if v == 0 {
			if len(cur) == 0 {
				break
			}
			out = append(out, string(utf16.Decode(cur)))
			cur = cur[:0]
			continue
		}
		cur = append(cur, v)
	}
	return out
}

// decodeDIB converts an uncompressed 24/32-bit device-independent bitmap.
func decodeDIB(d []byte) image.Image {
	if len(d) < 40 {
		return nil
	}
	hdr := int(binary.LittleEndian.Uint32(d))
	w := int(int32(binary.LittleEndian.Uint32(d[4:])))
	h := int(int32(binary.LittleEndian.Uint32(d[8:])))
	bpp := int(binary.LittleEndian.Uint16(d[14:]))
	comp := binary.LittleEndian.Uint32(d[16:])
	used := int(binary.LittleEndian.Uint32(d[32:]))
	if hdr < 40 || hdr > len(d) || w <= 0 || h == 0 || (bpp != 24 && bpp != 32) || (comp != 0 && comp != 3) {
		return nil
	}
	topDown := h < 0
	if topDown {
		h = -h
	}
	if w*h > 100_000_000 {
		return nil
	}
	off := hdr + used*4
	if comp == 3 && hdr == 40 {
		off += 12
	}
	stride := ((w*bpp + 31) / 32) * 4
	if off+stride*h > len(d) {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	var anyAlpha bool
	if bpp == 32 {
		for y := 0; y < h && !anyAlpha; y++ {
			row := d[off+y*stride:]
			for x := 0; x < w; x++ {
				if row[x*4+3] != 0 {
					anyAlpha = true
					break
				}
			}
		}
	}
	for y := 0; y < h; y++ {
		sy := h - 1 - y
		if topDown {
			sy = y
		}
		row := d[off+sy*stride:]
		for x := 0; x < w; x++ {
			if bpp == 24 {
				img.SetNRGBA(x, y, color.NRGBA{R: row[x*3+2], G: row[x*3+1], B: row[x*3], A: 255})
			} else {
				a := uint8(255)
				if anyAlpha {
					a = row[x*4+3]
				}
				img.SetNRGBA(x, y, color.NRGBA{R: row[x*4+2], G: row[x*4+1], B: row[x*4], A: a})
			}
		}
	}
	return img
}

// setData stores data under format on the (already open, emptied) clipboard.
func setData(format uint32, data []byte) error {
	h, _, _ := pGlobalAlloc.Call(0x0002 /* GMEM_MOVEABLE */, uintptr(len(data)))
	if h == 0 {
		return errors.New("out of memory")
	}
	p := globalLock(h)
	if p == nil {
		pGlobalFree.Call(h)
		return errors.New("cannot lock memory")
	}
	copy(unsafe.Slice((*byte)(p), len(data)), data)
	globalUnlock(h)
	if r, _, _ := pSetClipboardData.Call(uintptr(format), h); r == 0 {
		pGlobalFree.Call(h)
		return errors.New("cannot write the clipboard")
	}
	return nil // the system owns h now
}

func utf16Bytes(u []uint16) []byte {
	b := make([]byte, len(u)*2)
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	return b
}

func writeWith(f func() error) error {
	if err := openClipboard(); err != nil {
		return err
	}
	defer closeClipboard()
	pEmptyClipboard.Call()
	return f()
}

func (nativeClipboard) WriteText(s string) error {
	u := utf16.Encode([]rune(s))
	u = append(u, 0)
	return writeWith(func() error { return setData(cfUnicodeText, utf16Bytes(u)) })
}

func (nativeClipboard) WriteImage(data []byte) error {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	// 32-bit bottom-up BI_RGB DIB, premultiplied-free BGRA.
	dib := make([]byte, 40+w*h*4)
	binary.LittleEndian.PutUint32(dib[0:], 40)
	binary.LittleEndian.PutUint32(dib[4:], uint32(w))
	binary.LittleEndian.PutUint32(dib[8:], uint32(h))
	binary.LittleEndian.PutUint16(dib[12:], 1)
	binary.LittleEndian.PutUint16(dib[14:], 32)
	binary.LittleEndian.PutUint32(dib[20:], uint32(w*h*4))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			o := 40 + ((h-1-y)*w+x)*4
			dib[o], dib[o+1], dib[o+2], dib[o+3] = c.B, c.G, c.R, c.A
		}
	}
	return writeWith(func() error {
		if err := setData(fmtPNG, data); err != nil {
			return err
		}
		return setData(cfDIB, dib)
	})
}

func (nativeClipboard) WriteFiles(paths []string) error {
	if len(paths) == 0 {
		return errors.New("no files")
	}
	var u []uint16
	for _, p := range paths {
		u = append(u, utf16.Encode([]rune(p))...)
		u = append(u, 0)
	}
	u = append(u, 0)
	head := make([]byte, 20)
	binary.LittleEndian.PutUint32(head, 20)
	binary.LittleEndian.PutUint32(head[16:], 1) // wide characters
	return writeWith(func() error { return setData(cfHDrop, append(head, utf16Bytes(u)...)) })
}
