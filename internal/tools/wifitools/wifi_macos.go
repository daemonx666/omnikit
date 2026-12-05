package wifitools

import (
	"context"
	"strings"
)

// macOS logic, written against a runner so it can be tested on any OS with a fake.

// parseWifiDevice finds the Wi-Fi device (en0…) in `networksetup -listallhardwareports` output.
func parseWifiDevice(out string) string {
	port := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "Hardware Port:"); ok {
			port = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(line, "Device:"); ok && (port == "Wi-Fi" || port == "AirPort") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// parsePreferredNetworks reads `networksetup -listpreferredwirelessnetworks <dev>`:
// a header line, then one tab-indented SSID per line. Duplicates are dropped.
func parsePreferredNetworks(out string) []string {
	var res []string
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, "    ") {
			continue // header ("Preferred networks on en0:") or blank
		}
		name := strings.TrimPrefix(strings.TrimPrefix(line, "\t"), "    ")
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		res = append(res, name)
	}
	return res
}

// parseCurrentNetwork reads `networksetup -getairportnetwork <dev>`. Returns "" when not connected
// or when macOS hides the name (it prints "<redacted>" without Location permission on some versions).
func parseCurrentNetwork(out string) string {
	line := strings.TrimSpace(out)
	const prefix = "Current Wi-Fi Network:"
	if i := strings.Index(line, prefix); i >= 0 {
		name := strings.TrimSpace(line[i+len(prefix):])
		if name == "" || strings.EqualFold(name, "<redacted>") {
			return ""
		}
		return name
	}
	return ""
}

// classifySecurityError maps a failed `security find-generic-password` to a typed error.
func classifySecurityError(exit int, stderr string) error {
	s := strings.ToLower(stderr)
	switch {
	case strings.Contains(s, "cancel"): // "User canceled the operation."
		return wifiErr(CodeCancelled)
	case exit == 44 || strings.Contains(s, "could not be found"):
		return wifiErr(CodeNotFound)
	case strings.Contains(s, "not correct") || strings.Contains(s, "denied") || strings.Contains(s, "not allowed") || strings.Contains(s, "authorization"):
		return wifiErr(CodeDenied)
	}
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		msg = "security exited with an error"
	}
	return &plainError{msg}
}

type plainError struct{ msg string }

func (e *plainError) Error() string { return e.msg }

func macWifiDevice(ctx context.Context, run runner) (string, error) {
	out, _, exit, err := run(ctx, "networksetup", "-listallhardwareports")
	if err != nil || exit != 0 {
		return "", wifiErr(CodeUnsupported)
	}
	dev := parseWifiDevice(string(out))
	if dev == "" {
		return "", wifiErr(CodeNoWifi)
	}
	return dev, nil
}

func macList(ctx context.Context, run runner) (*WifiListResult, error) {
	dev, err := macWifiDevice(ctx, run)
	if err != nil {
		return nil, err
	}
	out, errOut, exit, err := run(ctx, "networksetup", "-listpreferredwirelessnetworks", dev)
	if err != nil {
		return nil, err
	}
	if exit != 0 {
		return nil, &plainError{strings.TrimSpace(string(errOut))}
	}
	cur := ""
	if o, _, ex, e := run(ctx, "networksetup", "-getairportnetwork", dev); e == nil && ex == 0 {
		cur = parseCurrentNetwork(string(o))
	}
	res := &WifiListResult{Interface: dev, Networks: []WifiNetwork{}}
	for _, n := range parsePreferredNetworks(string(out)) {
		res.Networks = append(res.Networks, WifiNetwork{SSID: n, Current: cur != "" && n == cur})
	}
	return res, nil
}

// macReveal asks the keychain for one password. The SSID is its own argv element (no shell).
func macReveal(ctx context.Context, run runner, ssid string) (string, error) {
	out, errOut, exit, err := run(ctx, "security", "find-generic-password", "-D", "AirPort network password", "-a", ssid, "-w")
	if err != nil {
		return "", err
	}
	if exit != 0 {
		return "", classifySecurityError(exit, string(errOut))
	}
	return trimNewline(out), nil
}
