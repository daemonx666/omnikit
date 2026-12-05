package capturetools

import (
	"fmt"
	"strconv"
)

// Capture modes.
const (
	ModeRegion = "region" // drag to select an area
	ModeWindow = "window" // click a window (macOS only)
	ModeFull   = "full"   // the whole screen(s)
)

// MaxDelaySeconds is the longest delay a capture can wait.
const MaxDelaySeconds = 30

func validMode(m string) bool { return m == ModeRegion || m == ModeWindow || m == ModeFull }

// clampDelay keeps a user supplied delay inside 0..MaxDelaySeconds.
func clampDelay(sec int) int {
	if sec < 0 {
		return 0
	}
	if sec > MaxDelaySeconds {
		return MaxDelaySeconds
	}
	return sec
}

// screencaptureArgs builds the arguments for macOS /usr/sbin/screencapture.
// -x silences the shutter sound, -t png fixes the format, -s allows only the
// drag-to-select mode, -w only window picking (with -o: no window shadow).
// The delay is waited by us (so OmniKit's own window can be hidden first),
// not with screencapture's -T.
func screencaptureArgs(mode, path string) ([]string, error) {
	if path == "" {
		return nil, fmt.Errorf("empty output path")
	}
	switch mode {
	case ModeRegion:
		return []string{"-i", "-s", "-x", "-t", "png", path}, nil
	case ModeWindow:
		return []string{"-i", "-w", "-o", "-x", "-t", "png", path}, nil
	case ModeFull:
		return []string{"-x", "-t", "png", path}, nil
	}
	return nil, fmt.Errorf("unknown capture mode %q", mode)
}

// formatHex returns "#RRGGBB" in upper case.
func formatHex(r, g, b uint8) string {
	return "#" + hex2(r) + hex2(g) + hex2(b)
}

func hex2(v uint8) string {
	s := strconv.FormatUint(uint64(v), 16)
	if len(s) < 2 {
		s = "0" + s
	}
	out := []byte(s)
	for i, c := range out {
		if c >= 'a' && c <= 'f' {
			out[i] = c - 32
		}
	}
	return string(out)
}

// validHex reports whether s is "#RRGGBB".
func validHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
