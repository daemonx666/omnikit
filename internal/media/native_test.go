package media

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// These fixtures are header-only data. No test executes any candidate, including
// the native-looking samples; all calls stop at the locator or rejection guard.
func nativeThin(cpu uint32, order binary.ByteOrder) []byte {
	size, magic := 32, uint32(0xfeedfacf)
	if cpu == mediaCPUX86 {
		size, magic = 28, 0xfeedface
	}
	data := make([]byte, size)
	order.PutUint32(data[:4], magic)
	order.PutUint32(data[4:8], cpu)
	order.PutUint32(data[12:16], 2) // MH_EXECUTE
	return data
}
func nativeFat(cpus []uint32, order binary.ByteOrder, wide bool) []byte {
	stride, magic := 20, uint32(0xcafebabe)
	if wide {
		stride, magic = 32, 0xcafebabf
	}
	offset := 8 + len(cpus)*stride
	data := make([]byte, offset)
	order.PutUint32(data[:4], magic)
	order.PutUint32(data[4:8], uint32(len(cpus)))
	for i, cpu := range cpus {
		entry := data[8+i*stride : 8+(i+1)*stride]
		slice := nativeThin(cpu, binary.LittleEndian)
		order.PutUint32(entry[:4], cpu)
		if wide {
			order.PutUint64(entry[8:16], uint64(offset))
			order.PutUint64(entry[16:24], uint64(len(slice)))
		} else {
			order.PutUint32(entry[8:12], uint32(offset))
			order.PutUint32(entry[12:16], uint32(len(slice)))
		}
		data = append(data, slice...)
		offset += len(slice)
	}
	return data
}
func nativeFixture(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMediaArchitectureStatic(t *testing.T) {
	for _, test := range []struct {
		name string
		data []byte
		want mediaArch
	}{
		{"thin-intel64-le", nativeThin(mediaCPUX8664, binary.LittleEndian), mediaIntelOnly},
		{"thin-intel64-be", nativeThin(mediaCPUX8664, binary.BigEndian), mediaIntelOnly},
		{"thin-intel32", nativeThin(mediaCPUX86, binary.LittleEndian), mediaIntelOnly},
		{"thin-arm64", nativeThin(mediaCPUARM64, binary.LittleEndian), mediaARM64},
		{"thin-arm64-be", nativeThin(mediaCPUARM64, binary.BigEndian), mediaARM64},
		{"universal", nativeFat([]uint32{mediaCPUX8664, mediaCPUARM64}, binary.BigEndian, false), mediaARM64},
		{"universal-le", nativeFat([]uint32{mediaCPUARM64, mediaCPUX8664}, binary.LittleEndian, false), mediaARM64},
		{"universal64", nativeFat([]uint32{mediaCPUX8664, mediaCPUARM64}, binary.BigEndian, true), mediaARM64},
		{"universal64-le", nativeFat([]uint32{mediaCPUARM64, mediaCPUX8664}, binary.LittleEndian, true), mediaARM64},
		{"intel-fat", nativeFat([]uint32{mediaCPUX86, mediaCPUX8664}, binary.BigEndian, false), mediaIntelOnly},
		{"script", []byte("#!/bin/sh\nprintf 'must not run'\n"), mediaNotMachO},
		{"short-script", []byte("#!"), mediaNotMachO},
		{"empty", nil, mediaNotMachO},
		{"truncated-thin", nativeThin(mediaCPUX8664, binary.LittleEndian)[:8], mediaInvalid},
		{"truncated-fat", []byte{0xca, 0xfe, 0xba, 0xbe}, mediaInvalid},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := mediaArchitecture(nativeFixture(t, test.data)); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestMediaArchitectureRejectsForgedUniversal(t *testing.T) {
	base := func() []byte { return nativeFat([]uint32{mediaCPUX8664, mediaCPUARM64}, binary.BigEndian, false) }
	wrongSlice := base()
	copy(wrongSlice[80:], nativeThin(mediaCPUX8664, binary.LittleEndian))
	outside := base()
	binary.BigEndian.PutUint32(outside[16:20], 0xfffffff0)
	overlap := base()
	binary.BigEndian.PutUint32(overlap[36:40], 48)
	hugeCount := base()
	binary.BigEndian.PutUint32(hugeCount[4:8], 0xffffffff)
	truncated := base()[:80]
	offset64 := nativeFat([]uint32{mediaCPUARM64}, binary.BigEndian, true)
	binary.BigEndian.PutUint64(offset64[16:24], ^uint64(0))
	size64 := nativeFat([]uint32{mediaCPUARM64}, binary.BigEndian, true)
	binary.BigEndian.PutUint64(size64[24:32], ^uint64(0))
	for name, data := range map[string][]byte{"wrong-slice-cpu": wrongSlice, "outside": outside, "overlap": overlap, "huge-count": hugeCount, "truncated": truncated, "offset64": offset64, "size64": size64} {
		t.Run(name, func(t *testing.T) {
			if got := mediaArchitecture(nativeFixture(t, data)); got != mediaInvalid {
				t.Fatalf("got %v, want invalid", got)
			}
		})
	}
}

func TestLocatorSkipsOldIntelOverrideAndCachedReplacement(t *testing.T) {
	const name = "omnikit-native-header-fixture"
	dir := t.TempDir()
	intel := nativeFixture(t, nativeThin(mediaCPUX8664, binary.LittleEndian))
	cached := nativeFixture(t, nativeThin(mediaCPUX8664, binary.LittleEndian))
	native := filepath.Join(dir, "bin", exeName(name))
	if err := os.MkdirAll(filepath.Dir(native), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(native, nativeThin(mediaCPUARM64, binary.LittleEndian), 0o755); err != nil {
		t.Fatal(err)
	}
	overrides := map[string]string{name: intel}
	locator := &Locator{DataDir: dir, Overrides: func() map[string]string { return overrides }, cache: map[string]string{name: cached}}
	got, err := locator.find(name, true)
	if err != nil || got != native {
		t.Fatalf("got %q, %v; want native candidate %q", got, err, native)
	}
	if overrides[name] != intel {
		t.Fatal("historical override was modified")
	}
	// An in-place replacement must be inspected despite the existing path cache.
	if err := os.WriteFile(native, nativeThin(mediaCPUX8664, binary.LittleEndian), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := locator.find(name, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cached Intel replacement accepted: %v", err)
	}
}

func TestLocatorRetainsScriptsAndOtherPlatformBehavior(t *testing.T) {
	script := nativeFixture(t, []byte("#!/bin/sh\nexit 99\n"))
	if !usableProgram(script, true) {
		t.Fatal("script wrapper should remain usable")
	}
	intel := nativeFixture(t, nativeThin(mediaCPUX8664, binary.LittleEndian))
	if usableProgram(intel, true) {
		t.Fatal("Intel-only program accepted for Apple silicon")
	}
	if !usableProgram(intel, false) {
		t.Fatal("changed behavior on an unrestricted platform")
	}
	if usableProgram(t.TempDir(), true) {
		t.Fatal("directory accepted as an executable")
	}
	if mediaArchitecture(filepath.Join(t.TempDir(), "missing")) != mediaInvalid {
		t.Fatal("missing file was accepted")
	}
}

func TestMediaSetProgramPathRejectsIntelBeforeSavingOrProbing(t *testing.T) {
	intel := nativeFixture(t, nativeThin(mediaCPUX8664, binary.LittleEndian))
	saved := false
	// FF is intentionally nil: even on a regression this test cannot execute a
	// sample through MediaProgram. The architecture guard must return first.
	service := &Service{SaveOverride: func(string, string) error { saved = true; return nil }}
	if _, err := service.setProgramPath("ffmpeg", intel, true); !errors.Is(err, ErrIntelOnly) || err.Error() != "MEDIA_INTEL_ONLY" {
		t.Fatalf("got %v, want MEDIA_INTEL_ONLY", err)
	}
	if saved {
		t.Fatal("Intel override was persisted before validation")
	}
}
