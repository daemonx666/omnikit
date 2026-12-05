//go:build windows

package wifitools

import (
	"context"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wlanapi         = windows.NewLazySystemDLL("wlanapi.dll")
	procOpenHandle  = wlanapi.NewProc("WlanOpenHandle")
	procCloseHandle = wlanapi.NewProc("WlanCloseHandle")
	procEnumIfaces  = wlanapi.NewProc("WlanEnumInterfaces")
	procGetProfList = wlanapi.NewProc("WlanGetProfileList")
	procGetProfile  = wlanapi.NewProc("WlanGetProfile")
	procQueryIface  = wlanapi.NewProc("WlanQueryInterface")
	procFreeMemory  = wlanapi.NewProc("WlanFreeMemory")
)

const (
	wlanProfileGetPlaintextKey  = 4
	wlanIntfOpcodeCurrentConn   = 7
	wlanInterfaceStateConnected = 1
	errorServiceNotActive       = 1062
	errorAccessDenied           = 5
)

type wlanInterfaceInfo struct {
	GUID  windows.GUID
	Desc  [256]uint16
	State uint32
}

type wlanInterfaceInfoList struct {
	N, Index uint32
	Info     [1]wlanInterfaceInfo
}

type wlanProfileInfo struct {
	Name  [256]uint16
	Flags uint32
}

type wlanProfileInfoList struct {
	N, Index uint32
	Info     [1]wlanProfileInfo
}

type wlanConnAttrs struct {
	State, Mode uint32
	Profile     [256]uint16
}

func prepareCmd(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

type wlanClient struct{ h uintptr }

func wlanOpen() (*wlanClient, error) {
	var negotiated uint32
	var h uintptr
	r, _, _ := procOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&negotiated)), uintptr(unsafe.Pointer(&h)))
	if r == errorServiceNotActive {
		return nil, wifiErr(CodeNoWifi) // WLAN AutoConfig service not running: no Wi-Fi adapter
	}
	if r != 0 {
		return nil, syscall.Errno(r)
	}
	return &wlanClient{h}, nil
}

func (c *wlanClient) close() { _, _, _ = procCloseHandle.Call(c.h, 0) }

func free(p unsafe.Pointer) {
	if p != nil {
		_, _, _ = procFreeMemory.Call(uintptr(p))
	}
}

func (c *wlanClient) interfaces() ([]wlanInterfaceInfo, error) {
	var list *wlanInterfaceInfoList
	r, _, _ := procEnumIfaces.Call(c.h, 0, uintptr(unsafe.Pointer(&list)))
	if r != 0 {
		return nil, syscall.Errno(r)
	}
	defer free(unsafe.Pointer(list))
	items := unsafe.Slice(&list.Info[0], list.N)
	return append([]wlanInterfaceInfo(nil), items...), nil
}

func (c *wlanClient) profileNames(guid *windows.GUID) ([]string, error) {
	var list *wlanProfileInfoList
	r, _, _ := procGetProfList.Call(c.h, uintptr(unsafe.Pointer(guid)), 0, uintptr(unsafe.Pointer(&list)))
	if r != 0 {
		return nil, syscall.Errno(r)
	}
	defer free(unsafe.Pointer(list))
	var names []string
	for _, it := range unsafe.Slice(&list.Info[0], list.N) {
		names = append(names, windows.UTF16ToString(it.Name[:]))
	}
	return names, nil
}

// profileXML returns the profile document. With plaintext set, Windows returns the key in clear
// if the caller is allowed to read it; otherwise keyMaterial stays encrypted and protected=true.
func (c *wlanClient) profileXML(guid *windows.GUID, name string, plaintext bool) (string, uint32, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "", 0, err
	}
	var flags uint32
	if plaintext {
		flags = wlanProfileGetPlaintextKey
	}
	var doc *uint16
	var access uint32
	r, _, _ := procGetProfile.Call(c.h, uintptr(unsafe.Pointer(guid)), uintptr(unsafe.Pointer(n)), 0,
		uintptr(unsafe.Pointer(&doc)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&access)))
	if r != 0 {
		return "", 0, syscall.Errno(r)
	}
	defer free(unsafe.Pointer(doc))
	return windows.UTF16PtrToString(doc), access, nil
}

// currentProfile returns the connected profile name of an interface ("" if none or unknown).
func (c *wlanClient) currentProfile(it *wlanInterfaceInfo) string {
	if it.State != wlanInterfaceStateConnected {
		return ""
	}
	var size uint32
	var data *wlanConnAttrs
	r, _, _ := procQueryIface.Call(c.h, uintptr(unsafe.Pointer(&it.GUID)), wlanIntfOpcodeCurrentConn, 0,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0)
	if r != 0 || data == nil {
		return "" // can be denied without location access; just do not mark
	}
	defer free(unsafe.Pointer(data))
	return windows.UTF16ToString(data.Profile[:])
}

func platformList(ctx context.Context) (*WifiListResult, error) {
	c, err := wlanOpen()
	if err != nil {
		return nil, err
	}
	defer c.close()
	ifs, err := c.interfaces()
	if err != nil {
		return nil, err
	}
	if len(ifs) == 0 {
		return nil, wifiErr(CodeNoWifi)
	}
	res := &WifiListResult{Interface: windows.UTF16ToString(ifs[0].Desc[:]), Networks: []WifiNetwork{}}
	seen := map[string]bool{}
	for i := range ifs {
		cur := c.currentProfile(&ifs[i])
		names, err := c.profileNames(&ifs[i].GUID)
		if err != nil {
			continue
		}
		for _, name := range names {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			n := WifiNetwork{SSID: name, Current: cur != "" && cur == name}
			// Without the plaintext flag no key is ever read here: we only want the authentication type.
			if doc, _, err := c.profileXML(&ifs[i].GUID, name, false); err == nil {
				if p, err := parseProfileXML(doc); err == nil {
					n.SSID, n.Security = p.SSID, p.Security
				}
			}
			if seen[n.SSID] {
				continue
			}
			seen[n.SSID] = true
			res.Networks = append(res.Networks, n)
		}
	}
	return res, nil
}

func platformReveal(ctx context.Context, ssid string) (string, error) {
	c, err := wlanOpen()
	if err != nil {
		return "", err
	}
	defer c.close()
	ifs, err := c.interfaces()
	if err != nil {
		return "", err
	}
	for i := range ifs {
		names, err := c.profileNames(&ifs[i].GUID)
		if err != nil {
			continue
		}
		for _, name := range names {
			doc, _, err := c.profileXML(&ifs[i].GUID, name, true)
			if err != nil {
				if name == ssid && err == syscall.Errno(errorAccessDenied) {
					return winNetshKey(ctx, name)
				}
				continue
			}
			p, err := parseProfileXML(doc)
			if err != nil || (p.SSID != ssid && name != ssid) {
				continue
			}
			if !p.HasKey {
				return "", nil // open network: no password
			}
			if !p.Protected {
				return p.KeyMaterial, nil
			}
			return winNetshKey(ctx, name)
		}
	}
	return "", wifiErr(CodeNotFound)
}

// winNetshKey is the fallback when the WLAN API returned the key encrypted (not elevated).
func winNetshKey(ctx context.Context, profile string) (string, error) {
	out, _, exit, err := execRunner(ctx, "netsh", "wlan", "show", "profile", "name="+profile, "key=clear")
	if err != nil {
		return "", err
	}
	if exit != 0 {
		return "", wifiErr(CodeDenied)
	}
	if key, ok := parseNetshKey(string(out)); ok {
		return key, nil
	}
	return "", wifiErr(CodeDenied) // key hidden: netsh needs an elevated process for this profile
}
