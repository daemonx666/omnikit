//go:build windows

package aisystools

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows has no cheap, reliable "selected text" API (UI Automation does not work in many apps),
// so the selection is read by pressing Ctrl+C and restoring the clipboard afterwards.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pSendInput        = user32.NewProc("SendInput")
	pGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	pGetSequence      = user32.NewProc("GetClipboardSequenceNumber")
	pOpenClipboard    = user32.NewProc("OpenClipboard")
	pCloseClipboard   = user32.NewProc("CloseClipboard")
	pEmptyClipboard   = user32.NewProc("EmptyClipboard")
	pEnumFormats      = user32.NewProc("EnumClipboardFormats")
	pGetClipboardData = user32.NewProc("GetClipboardData")
	pSetClipboardData = user32.NewProc("SetClipboardData")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	pGlobalFree       = kernel32.NewProc("GlobalFree")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	pGlobalSize       = kernel32.NewProc("GlobalSize")
)

const (
	vkShift, vkControl, vkMenu, vkLWin, vkRWin = 0x10, 0x11, 0x12, 0x5B, 0x5C
	vkC                                        = 0x43

	inputKeyboard = 1
	keyeventKeyUp = 0x0002
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

func newSystem() system {
	return system{goos: "windows", ax: winAX{}, pb: winPB{}, kb: winKB{}}
}

// winAX: there is no accessibility reader; Trusted is true because no permission exists.
type winAX struct{}

func (winAX) Trusted() bool                 { return true }
func (winAX) SelectedText() (string, error) { return "", errNoAccessibility }

// ---- keyboard --------------------------------------------------------------------------

// keybdInput is INPUT with a KEYBDINPUT union member for 64-bit Windows (40 bytes).
type keybdInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

type winKB struct{}

var modifierKeys = []uint16{vkShift, vkMenu, vkLWin, vkRWin, vkControl}

func keyDown(vk uint16) bool {
	r, _, _ := pGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

func (winKB) ModifiersHeld() bool {
	for _, vk := range modifierKeys {
		if keyDown(vk) {
			return true
		}
	}
	return false
}

func (winKB) Copy() error {
	var in []keybdInput
	// Release whatever the user still holds from the global shortcut, so the app sees plain Ctrl+C.
	for _, vk := range modifierKeys {
		if keyDown(vk) {
			in = append(in, keybdInput{typ: inputKeyboard, vk: vk, flags: keyeventKeyUp})
		}
	}
	in = append(in,
		keybdInput{typ: inputKeyboard, vk: vkControl},
		keybdInput{typ: inputKeyboard, vk: vkC},
		keybdInput{typ: inputKeyboard, vk: vkC, flags: keyeventKeyUp},
		keybdInput{typ: inputKeyboard, vk: vkControl, flags: keyeventKeyUp},
	)
	n, _, err := pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		if err == nil || err == windows.ERROR_SUCCESS {
			err = errors.New("input was blocked")
		}
		return err
	}
	return nil
}

// ---- clipboard -------------------------------------------------------------------------

type winPB struct{}

type clipFormat struct {
	format uint32
	data   []byte
}

func openClipboard() bool {
	for i := 0; i < 10; i++ {
		if r, _, _ := pOpenClipboard.Call(0); r != 0 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// globalLock locks a clipboard memory handle; the memory belongs to the system, not the Go heap.
func globalLock(h uintptr) unsafe.Pointer {
	r, _, _ := pGlobalLock.Call(h)
	return *(*unsafe.Pointer)(unsafe.Pointer(&r))
}

func closeClipboard() { pCloseClipboard.Call() }

func (winPB) ChangeCount() int {
	r, _, _ := pGetSequence.Call()
	return int(r)
}

func (winPB) Text() string {
	if !openClipboard() {
		return ""
	}
	defer closeClipboard()
	h, _, _ := pGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	p := globalLock(h)
	if p == nil {
		return ""
	}
	defer pGlobalUnlock.Call(h)
	sz, _, _ := pGlobalSize.Call(h)
	units := unsafe.Slice((*uint16)(p), int(sz)/2)
	n := 0
	for n < len(units) && units[n] != 0 {
		n++
	}
	return windows.UTF16ToString(append(units[:n:n], 0))
}

// savable reports whether a clipboard format is plain global memory (not a GDI handle).
func savable(f uint32) bool {
	switch {
	case f == 2 || f == 3 || f == 9 || f == 14: // CF_BITMAP, CF_METAFILEPICT, CF_PALETTE, CF_ENHMETAFILE
		return false
	case f >= 0x80 && f <= 0x8E, f >= 0x200 && f <= 0x3FF: // display and private GDI ranges
		return false
	}
	return true
}

// Snapshot copies every plain-memory format (text, HTML, RTF, DIB images, file lists …).
// GDI-handle formats are skipped; Windows rebuilds CF_BITMAP from the saved DIB.
func (winPB) Snapshot() any {
	if !openClipboard() {
		return []clipFormat(nil)
	}
	defer closeClipboard()
	var out []clipFormat
	f := uintptr(0)
	for {
		r, _, _ := pEnumFormats.Call(f)
		if r == 0 {
			break
		}
		f = r
		if !savable(uint32(f)) {
			continue
		}
		h, _, _ := pGetClipboardData.Call(f)
		if h == 0 {
			continue
		}
		sz, _, _ := pGlobalSize.Call(h)
		if sz == 0 || sz > 256<<20 {
			continue
		}
		p := globalLock(h)
		if p == nil {
			continue
		}
		data := append([]byte(nil), unsafe.Slice((*byte)(p), int(sz))...)
		pGlobalUnlock.Call(h)
		out = append(out, clipFormat{uint32(f), data})
	}
	return out
}

func (winPB) Restore(snap any) {
	formats, _ := snap.([]clipFormat)
	if !openClipboard() {
		return
	}
	defer closeClipboard()
	pEmptyClipboard.Call()
	for _, cf := range formats {
		h, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(len(cf.data)))
		if h == 0 {
			continue
		}
		p := globalLock(h)
		if p == nil {
			pGlobalFree.Call(h)
			continue
		}
		copy(unsafe.Slice((*byte)(p), len(cf.data)), cf.data)
		pGlobalUnlock.Call(h)
		if r, _, _ := pSetClipboardData.Call(uintptr(cf.format), h); r == 0 {
			pGlobalFree.Call(h)
		}
	}
}

func (winPB) Release(any) {}
