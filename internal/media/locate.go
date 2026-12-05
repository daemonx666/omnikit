// Package media finds and runs external media programs (FFmpeg, whisper.cpp)
// for the audio, video and speech tools.
//
// OmniKit ships an LGPL FFmpeg build as a separate, replaceable executable
// (see docs/licensing.md). During development, or when the user prefers, a
// system install is used instead.
package media

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Locator finds external programs.
type Locator struct {
	// DataDir is OmniKit's app data folder; downloaded programs live in DataDir/bin.
	DataDir string
	// Overrides returns user-set paths by program name (Settings → binaryPaths).
	Overrides func() map[string]string

	mu    sync.Mutex
	cache map[string]string
}

// ErrNotFound means the program is not installed anywhere OmniKit looks.
var ErrNotFound = errors.New("not found")

func exeName(name string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(name), ".exe") {
		return name + ".exe"
	}
	return name
}

// Candidates lists where OmniKit looks for a program, in order.
// GUI apps on macOS do not get the shell's PATH, so common install folders are listed explicitly.
func (l *Locator) Candidates(name string) []string {
	file := exeName(name)
	var out []string
	if l.Overrides != nil {
		if p := l.Overrides()[name]; p != "" {
			out = append(out, p)
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		out = append(out, filepath.Join(dir, file))
		if runtime.GOOS == "darwin" {
			out = append(out, filepath.Join(dir, "..", "Resources", "bin", file))
		}
		out = append(out, filepath.Join(dir, "bin", file))
	}
	if l.DataDir != "" {
		out = append(out, filepath.Join(l.DataDir, "bin", file))
	}
	if p, err := exec.LookPath(file); err == nil {
		out = append(out, p)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		out = append(out, "/opt/homebrew/bin/"+file, "/usr/local/bin/"+file, "/opt/local/bin/"+file)
		if home != "" {
			out = append(out, filepath.Join(home, ".local", "bin", file))
		}
	case "windows":
		if home != "" {
			out = append(out,
				filepath.Join(home, "scoop", "shims", file),
				filepath.Join(home, "AppData", "Local", "Microsoft", "WinGet", "Links", file))
		}
		out = append(out, `C:\ProgramData\chocolatey\bin\`+file, `C:\ffmpeg\bin\`+file)
	default:
		out = append(out, "/usr/local/bin/"+file, "/usr/bin/"+file)
	}
	return out
}

// Find returns the first existing executable for name.
func (l *Locator) Find(name string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if p, ok := l.cache[name]; ok {
		if isExec(p) {
			return p, nil
		}
		delete(l.cache, name)
	}
	for _, c := range l.Candidates(name) {
		if isExec(c) {
			if l.cache == nil {
				l.cache = map[string]string{}
			}
			abs, _ := filepath.Abs(c)
			l.cache[name] = abs
			return abs, nil
		}
	}
	return "", ErrNotFound
}

// Forget clears the cached path (after the user changes the override).
func (l *Locator) Forget(name string) {
	l.mu.Lock()
	delete(l.cache, name)
	l.mu.Unlock()
}

func isExec(p string) bool {
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return fi.Mode()&0o111 != 0
}
