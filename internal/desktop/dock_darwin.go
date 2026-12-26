package desktop

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

static void omnikitShowInDock(void) {
	if ([NSApp activationPolicy] != NSApplicationActivationPolicyRegular) {
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	}
	[NSApp activateIgnoringOtherApps:YES];
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// showInDock gives the app its Dock icon back after a background start (which
// runs as an accessory app, menu bar only) and brings it to the front.
func showInDock() {
	application.InvokeAsync(func() { C.omnikitShowInDock() })
}
