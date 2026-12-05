//go:build darwin

package aisystools

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework AppKit -framework ApplicationServices -framework CoreGraphics
#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#include <stdlib.h>
#include <unistd.h>

// Only looks at the permission; the prompting variant (AXIsProcessTrustedWithOptions) is never called.
static int omnikitAXTrusted(void) { return AXIsProcessTrusted() ? 1 : 0; }

// The selected text of the focused UI element, or NULL (caller frees).
static char *omnikitAXSelectedText(void) {
	AXUIElementRef sys = AXUIElementCreateSystemWide();
	if (!sys) return NULL;
	AXUIElementSetMessagingTimeout(sys, 0.4f);
	CFTypeRef focused = NULL;
	AXError e = AXUIElementCopyAttributeValue(sys, kAXFocusedUIElementAttribute, &focused);
	CFRelease(sys);
	if (e != kAXErrorSuccess || !focused) return NULL;
	CFTypeRef val = NULL;
	e = AXUIElementCopyAttributeValue((AXUIElementRef)focused, kAXSelectedTextAttribute, &val);
	CFRelease(focused);
	if (e != kAXErrorSuccess || !val) return NULL;
	char *out = NULL;
	if (CFGetTypeID(val) == CFStringGetTypeID()) {
		const char *s = [(__bridge NSString *)val UTF8String];
		if (s) out = strdup(s);
	}
	CFRelease(val);
	return out;
}

static long omnikitPBChangeCount(void) { return (long)[[NSPasteboard generalPasteboard] changeCount]; }

static char *omnikitPBText(void) {
	NSString *s = [[NSPasteboard generalPasteboard] stringForType:NSPasteboardTypeString];
	if (!s) return NULL;
	const char *u = [s UTF8String];
	return u ? strdup(u) : NULL;
}

// Snapshots keep every item and type of the general pasteboard so images and files survive too.
static NSMutableDictionary<NSNumber *, NSArray *> *omnikitSnaps;
static long omnikitSnapNext = 1;

static long omnikitPBSnapshot(void) {
	@autoreleasepool {
		NSMutableArray *items = [NSMutableArray array];
		for (NSPasteboardItem *it in [[NSPasteboard generalPasteboard] pasteboardItems]) {
			NSMutableDictionary *d = [NSMutableDictionary dictionary];
			for (NSPasteboardType t in it.types) {
				if ([t hasPrefix:@"dyn."]) continue;
				NSData *data = [it dataForType:t];
				if (data) d[t] = data;
			}
			if (d.count) [items addObject:d];
		}
		@synchronized([NSPasteboard class]) {
			if (!omnikitSnaps) omnikitSnaps = [NSMutableDictionary dictionary];
			long id = omnikitSnapNext++;
			omnikitSnaps[@(id)] = items;
			return id;
		}
	}
}

static void omnikitPBRestore(long id) {
	@autoreleasepool {
		NSArray *items = nil;
		@synchronized([NSPasteboard class]) {
			items = omnikitSnaps[@(id)];
			[omnikitSnaps removeObjectForKey:@(id)];
		}
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		[pb clearContents];
		NSMutableArray *out = [NSMutableArray array];
		for (NSDictionary *d in items) {
			NSPasteboardItem *it = [[NSPasteboardItem alloc] init];
			for (NSPasteboardType t in d) [it setData:d[t] forType:t];
			[out addObject:it];
		}
		if (out.count) [pb writeObjects:out];
	}
}

static void omnikitPBRelease(long id) {
	@synchronized([NSPasteboard class]) { [omnikitSnaps removeObjectForKey:@(id)]; }
}

static int omnikitModifiersHeld(void) {
	CGEventFlags f = CGEventSourceFlagsState(kCGEventSourceStateCombinedSessionState);
	CGEventFlags mask = kCGEventFlagMaskShift | kCGEventFlagMaskControl | kCGEventFlagMaskAlternate | kCGEventFlagMaskCommand;
	return (f & mask) ? 1 : 0;
}

// Presses Command+C (ANSI key code 8) with exactly the Command flag.
static int omnikitSendCopy(void) {
	CGEventSourceRef src = CGEventSourceCreate(kCGEventSourceStateCombinedSessionState);
	CGEventRef down = CGEventCreateKeyboardEvent(src, (CGKeyCode)8, true);
	CGEventRef up = CGEventCreateKeyboardEvent(src, (CGKeyCode)8, false);
	if (src) CFRelease(src);
	if (!down || !up) {
		if (down) CFRelease(down);
		if (up) CFRelease(up);
		return 0;
	}
	CGEventSetFlags(down, kCGEventFlagMaskCommand);
	CGEventSetFlags(up, kCGEventFlagMaskCommand);
	CGEventPost(kCGHIDEventTap, down);
	usleep(8000);
	CGEventPost(kCGHIDEventTap, up);
	CFRelease(down);
	CFRelease(up);
	return 1;
}
*/
import "C"

import (
	"errors"
	"os/exec"
	"unsafe"
)

const accessibilityPane = "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"

func newSystem() system {
	return system{
		goos:              "darwin",
		ax:                macAX{},
		pb:                macPB{},
		kb:                macKB{},
		openAccessibility: func() error { return exec.Command("open", accessibilityPane).Start() },
	}
}

type macAX struct{}

func (macAX) Trusted() bool { return C.omnikitAXTrusted() != 0 }

func (macAX) SelectedText() (string, error) {
	p := C.omnikitAXSelectedText()
	if p == nil {
		return "", errNoAccessibility
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p), nil
}

type macPB struct{}

func (macPB) ChangeCount() int { return int(C.omnikitPBChangeCount()) }
func (macPB) Text() string {
	p := C.omnikitPBText()
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}
func (macPB) Snapshot() any    { return int64(C.omnikitPBSnapshot()) }
func (macPB) Restore(snap any) { C.omnikitPBRestore(C.long(snap.(int64))) }
func (macPB) Release(snap any) { C.omnikitPBRelease(C.long(snap.(int64))) }

type macKB struct{}

func (macKB) ModifiersHeld() bool { return C.omnikitModifiersHeld() != 0 }
func (macKB) Copy() error {
	if C.omnikitSendCopy() == 0 {
		return errors.New("could not create the keyboard event")
	}
	return nil
}
