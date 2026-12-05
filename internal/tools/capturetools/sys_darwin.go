//go:build darwin

package capturetools

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework AppKit -framework CoreGraphics
#import <AppKit/AppKit.h>
#import <CoreGraphics/CoreGraphics.h>

extern void omnikitColorSampled(int id, int ok, int r, int g, int b);

// Only looks: it never shows the system permission dialog.
static int omnikitScreenAccess(void) {
	if (@available(macOS 10.15, *)) return CGPreflightScreenCaptureAccess() ? 1 : 0;
	return 1;
}

static NSColorSampler *omnikitSampler API_AVAILABLE(macos(10.15));

// NSColorSampler must run on the main thread. It shows the system magnifier,
// needs no Screen Recording permission, and calls back with nil on Esc.
static void omnikitSampleColor(int id) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (@available(macOS 10.15, *)) {
			omnikitSampler = [[NSColorSampler alloc] init];
			[omnikitSampler showSamplerWithSelectionHandler:^(NSColor *c) {
				NSColor *s = c ? [c colorUsingColorSpace:[NSColorSpace sRGBColorSpace]] : nil;
				if (!s) {
					omnikitColorSampled(id, 0, 0, 0, 0);
				} else {
					omnikitColorSampled(id, 1, (int)lround(s.redComponent * 255), (int)lround(s.greenComponent * 255), (int)lround(s.blueComponent * 255));
				}
				omnikitSampler = nil;
			}];
		} else {
			omnikitColorSampled(id, 0, 0, 0, 0);
		}
	});
}
*/
import "C"

import (
	"context"
	"errors"
	"image"
	"os/exec"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const screenRecordingPane = "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture"

func newSystem() system {
	return system{
		goos:           "darwin",
		supported:      true,
		canWindow:      true,
		hasPermission:  func() bool { return C.omnikitScreenAccess() == 1 },
		openPermission: func() error { return exec.Command("open", screenRecordingPane).Start() },
		screencapture: func(ctx context.Context, args []string) error {
			return exec.CommandContext(ctx, "/usr/sbin/screencapture", args...).Run()
		},
		sampleColor: sampleColor,
	}
}

func physicalToDip(r image.Rectangle) *application.Rect {
	return &application.Rect{X: r.Min.X, Y: r.Min.Y, Width: r.Dx(), Height: r.Dy()}
}

type sampled struct {
	ok      bool
	r, g, b uint8
}

var (
	sampleMu    sync.Mutex
	sampleNext  atomic.Int32
	sampleWaits = map[int32]chan sampled{}
)

//export omnikitColorSampled
func omnikitColorSampled(id, ok, r, g, b C.int) {
	sampleMu.Lock()
	ch := sampleWaits[int32(id)]
	delete(sampleWaits, int32(id))
	sampleMu.Unlock()
	if ch != nil {
		ch <- sampled{ok: ok == 1, r: uint8(r), g: uint8(g), b: uint8(b)}
	}
}

func sampleColor(ctx context.Context) (r, g, b uint8, ok bool, err error) {
	id := sampleNext.Add(1)
	ch := make(chan sampled, 1)
	sampleMu.Lock()
	sampleWaits[id] = ch
	sampleMu.Unlock()
	C.omnikitSampleColor(C.int(id))
	select {
	case s := <-ch:
		return s.r, s.g, s.b, s.ok, nil
	case <-ctx.Done():
		sampleMu.Lock()
		delete(sampleWaits, id)
		sampleMu.Unlock()
		return 0, 0, 0, false, errors.New("color picking timed out")
	}
}
