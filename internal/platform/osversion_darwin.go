package platform

import (
	"os/exec"
	"strings"
)

// OSVersion returns a readable OS name and version, e.g. "macOS 15.2".
func OSVersion() string {
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return "macOS"
	}
	return "macOS " + strings.TrimSpace(string(out))
}
