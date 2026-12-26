// Package media finds and runs external media programs (FFmpeg, whisper.cpp)
// for the audio, video and speech tools.
//
// OmniKit ships an LGPL FFmpeg build as a separate, replaceable executable
// (see docs/licensing.md). During development, or when the user prefers, a
// system install is used instead.
package media

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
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

// ErrIntelOnly identifies a new override that requires Intel emulation on Apple silicon.
var ErrIntelOnly = errors.New("MEDIA_INTEL_ONLY")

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
	return l.find(name, nativeMediaRequired())
}

func nativeMediaRequired() bool { return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" }

// The explicit flag makes static architecture selection testable on every host.
func (l *Locator) find(name string, requireNative bool) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if p, ok := l.cache[name]; ok {
		if usableProgram(p, requireNative) {
			return p, nil
		}
		delete(l.cache, name)
	}
	for _, c := range l.Candidates(name) {
		if usableProgram(c, requireNative) {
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
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return fi.Mode()&0o111 != 0
}

// Script wrappers and other existing non-Mach-O paths keep their old behavior.
// On Apple silicon, all Mach-O candidates must contain a real arm64 slice.
func usableProgram(path string, requireNative bool) bool {
	if !isExec(path) {
		return false
	}
	if !requireNative {
		return true
	}
	kind := mediaArchitecture(path)
	return kind == mediaNotMachO || kind == mediaARM64
}

type mediaArch uint8

const (
	mediaNotMachO mediaArch = iota
	mediaARM64
	mediaIntelOnly
	mediaForeign
	mediaInvalid
)
const (
	mediaCPUX86       uint32 = 7
	mediaCPUX8664     uint32 = 0x01000007
	mediaCPUARM64     uint32 = 0x0100000c
	mediaMaxFatSlices        = 64
)

// Reads at most a 2 KiB fat table plus 32 bytes per slice; never parses load commands or
// executable payloads and never starts a probing program. Rechecked even on cache
// hits, so replacing a cached executable with an Intel build cannot bypass it.
func mediaArchitecture(path string) mediaArch {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return mediaInvalid
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 0 {
		return mediaInvalid
	}
	var header [8]byte
	n, err := file.ReadAt(header[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return mediaInvalid
	}
	if n < 4 {
		return mediaNotMachO
	}
	magic := binary.BigEndian.Uint32(header[:4])
	switch magic {
	case 0xfeedface, 0xcefaedfe, 0xfeedfacf, 0xcffaedfe:
		cpu, valid := mediaThinCPU(file, 0, uint64(info.Size()))
		if !valid {
			return mediaInvalid
		}
		return mediaCPUKind(cpu)
	case 0xcafebabe, 0xbebafeca, 0xcafebabf, 0xbfbafeca:
		if n < len(header) {
			return mediaInvalid
		}
	default:
		return mediaNotMachO
	}
	var order binary.ByteOrder = binary.BigEndian
	if magic == 0xbebafeca || magic == 0xbfbafeca {
		order = binary.LittleEndian
	}
	count := order.Uint32(header[4:])
	if count == 0 || count > mediaMaxFatSlices {
		return mediaInvalid
	}
	stride := 20
	fat64 := magic == 0xcafebabf || magic == 0xbfbafeca
	if fat64 {
		stride = 32
	}
	tableEnd := uint64(8 + int(count)*stride)
	total := uint64(info.Size())
	if tableEnd > total {
		return mediaInvalid
	}
	table := make([]byte, int(count)*stride)
	if _, err := file.ReadAt(table, 8); err != nil {
		return mediaInvalid
	}
	type extent struct{ start, end uint64 }
	ranges := make([]extent, 0, int(count))
	native, onlyIntel := false, true
	for i := range int(count) {
		entry := table[i*stride : (i+1)*stride]
		cpu := order.Uint32(entry[:4])
		offset, size := uint64(order.Uint32(entry[8:12])), uint64(order.Uint32(entry[12:16]))
		if fat64 {
			offset, size = order.Uint64(entry[8:16]), order.Uint64(entry[16:24])
		}
		if offset < tableEnd || offset > total || size > total-offset {
			return mediaInvalid
		}
		for _, previous := range ranges {
			if offset < previous.end && previous.start < offset+size {
				return mediaInvalid
			}
		}
		sliceCPU, valid := mediaThinCPU(file, int64(offset), size)
		if !valid || sliceCPU != cpu {
			return mediaInvalid
		}
		ranges = append(ranges, extent{offset, offset + size})
		native = native || cpu == mediaCPUARM64
		onlyIntel = onlyIntel && (cpu == mediaCPUX86 || cpu == mediaCPUX8664)
	}
	if native {
		return mediaARM64
	}
	if onlyIntel {
		return mediaIntelOnly
	}
	return mediaForeign
}

func mediaCPUKind(cpu uint32) mediaArch {
	switch cpu {
	case mediaCPUARM64:
		return mediaARM64
	case mediaCPUX86, mediaCPUX8664:
		return mediaIntelOnly
	default:
		return mediaForeign
	}
}
func mediaThinCPU(reader io.ReaderAt, offset int64, available uint64) (uint32, bool) {
	var header [32]byte
	n, err := reader.ReadAt(header[:], offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, false
	}
	if n < 4 {
		return 0, false
	}
	var order binary.ByteOrder
	needed := 28
	switch binary.BigEndian.Uint32(header[:4]) {
	case 0xfeedface:
		order = binary.BigEndian
	case 0xcefaedfe:
		order = binary.LittleEndian
	case 0xfeedfacf:
		order = binary.BigEndian
		needed = 32
	case 0xcffaedfe:
		order = binary.LittleEndian
		needed = 32
	default:
		return 0, false
	}
	if n < needed || available < uint64(needed) {
		return 0, false
	}
	cpu := order.Uint32(header[4:8])
	if (cpu == mediaCPUARM64 || cpu == mediaCPUX8664) && needed != 32 {
		return 0, false
	}
	return cpu, true
}
