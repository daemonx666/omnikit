package platform

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// OSVersion returns a readable OS name and version, e.g. "Windows 11 24H2 (26100)".
func OSVersion() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "Windows"
	}
	defer k.Close()
	build, _, _ := k.GetStringValue("CurrentBuildNumber")
	display, _, _ := k.GetStringValue("DisplayVersion")
	// ProductName still says "Windows 10" on Windows 11; the build number tells them apart.
	name := "Windows 10"
	var n int
	fmt.Sscan(build, &n)
	if n >= 22000 {
		name = "Windows 11"
	}
	if display != "" {
		name += " " + display
	}
	if build != "" {
		name += " (" + build + ")"
	}
	return name
}
