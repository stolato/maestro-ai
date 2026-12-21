package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
#import <AppKit/AppKit.h>

static void setBadge(const char *text) {
	NSString *label = text[0] ? [NSString stringWithUTF8String:text] : nil;
	dispatch_async(dispatch_get_main_queue(), ^{ [[NSApp dockTile] setBadgeLabel:label]; });
}

// Bounces the icon once, and only when the app is not in front.
static void bounce(void) {
	dispatch_async(dispatch_get_main_queue(), ^{ [NSApp requestUserAttention:NSInformationalRequest]; });
}
*/
import "C"

import (
	"strconv"
	"unsafe"
)

// badge is the Dock label: "!" when the user is needed, else how many are working, else nothing.
func badge(working, waiting int) string {
	switch {
	case waiting > 0:
		return "!"
	case working > 0:
		return strconv.Itoa(working)
	}
	return ""
}

// setDock changes the label only when it changes; does nothing outside the running app, as in tests.
func (a *App) setDock(label string) {
	if a.ctx == nil || label == a.dock {
		return
	}
	a.dock = label
	c := C.CString(label)
	defer C.free(unsafe.Pointer(c))
	C.setBadge(c)
}

func (a *App) bounce() {
	if a.ctx != nil {
		C.bounce()
	}
}
