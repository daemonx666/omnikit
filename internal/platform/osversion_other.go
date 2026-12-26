//go:build !darwin && !windows

package platform

import "runtime"

// OSVersion returns the OS name.
func OSVersion() string { return runtime.GOOS }
