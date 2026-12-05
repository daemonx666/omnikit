// Package platform wraps the few OS calls file tools need:
// showing a file in Finder / Explorer, opening it with the default app,
// and moving files to the Trash / Recycle Bin.
package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Reveal shows path selected in Finder (macOS) or Explorer (Windows).
func Reveal(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	case "windows":
		return exec.Command("explorer", "/select,"+filepath.Clean(path)).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(path)).Start()
	}
}

// Open opens path with its default application (or a folder in the file manager).
func Open(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

// ErrTrashUnsupported is returned where no recycle bin is available.
var ErrTrashUnsupported = errors.New("moving to trash is not supported on this system")

// Trash moves path to the Trash / Recycle Bin so the user can restore it.
// It never deletes permanently.
func Trash(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err != nil {
		return err
	}
	return trash(abs)
}
