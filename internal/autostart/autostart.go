// Package autostart turns "launch at login" on and off.
//
//   - macOS: a LaunchAgent at ~/Library/LaunchAgents/<Label>.plist. It works on
//     macOS 12 and with ad-hoc signed apps, unlike SMAppService.
//   - Windows: a value named OmniKit under HKCU\...\CurrentVersion\Run, which
//     needs no administrator rights and works for the installed app and the zip.
//
// The login item runs the app with Flag, so it starts in the menu bar / tray
// without opening its window. The system's state is the truth: Enabled reads it.
package autostart

import "errors"

// Label identifies OmniKit's login item.
const Label = "io.github.daemonx666.omnikit"

// Flag is passed to the app when it starts at login.
const Flag = "--background"

// ErrUnsupported is returned on systems without a login item implementation.
var ErrUnsupported = errors.New("launch at login is not supported on this system")

// Enabled reports whether OmniKit starts at login.
func Enabled() (bool, error) { return enabled() }

// Set turns launch at login on (for the executable exe) or off.
func Set(on bool, exe string) error {
	if on {
		return enable(exe)
	}
	return disable()
}
