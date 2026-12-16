//go:build darwin && !server

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit
#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

static NSPasteboard *pasteboard(const char *name) {
	return name ? [NSPasteboard pasteboardWithName:@(name)] : NSPasteboard.generalPasteboard;
}

// putSecret returns the clipboard's change count, or -1.
static long long putSecret(const char *name, const char *secret, size_t length) {
	@autoreleasepool {
		NSString *text = length ? [[NSString alloc] initWithBytes:secret length:length encoding:NSUTF8StringEncoding] : @"";
		if (!text) return -1;
		NSPasteboard *b = pasteboard(name);
		// Keeps the secret off the user's other devices.
		[b prepareForNewContentsWithOptions:NSPasteboardContentsCurrentHostOnly];
		// Clipboard managers skip what carries these: https://nspasteboard.org
		[b setString:@"" forType:@"org.nspasteboard.ConcealedType"];
		[b setString:@"" forType:@"org.nspasteboard.TransientType"];
		return [b setString:text forType:NSPasteboardTypeString] ? b.changeCount : -1;
	}
}

static void clearSecret(const char *name, long long mark) {
	@autoreleasepool {
		NSPasteboard *b = pasteboard(name);
		if (b.changeCount == mark) [b clearContents];
	}
}

// Not public, so macOS may drop these. Then the window test fails, not the app.
@interface WKPreferences (Strongroom)
+ (NSArray *)_features;
- (void)_setEnabled:(BOOL)enabled forFeature:(id)feature;
@end

// closeLeaks blocks what could reach other computers in spite of the page's
// content security policy: WebRTC, early connections, and name lookups.
static void closeLeaks(WKWebView *view, void (^then)(void)) {
	WKPreferences *p = view.configuration.preferences;
	if ([WKPreferences respondsToSelector:@selector(_features)] && [p respondsToSelector:@selector(_setEnabled:forFeature:)])
		for (id feature in WKPreferences._features)
			if ([@[@"PeerConnectionEnabled", @"LinkPreconnect"] containsObject:[feature valueForKey:@"key"]])
				[p _setEnabled:NO forFeature:feature];

	NSString *rules = @"[{\"trigger\": {\"url-filter\": \".*\"}, \"action\": {\"type\": \"block\"}},"
		"{\"trigger\": {\"url-filter\": \"^wails://\"}, \"action\": {\"type\": \"ignore-previous-rules\"}}]";
	[WKContentRuleListStore.defaultStore compileContentRuleListForIdentifier:@"only-the-app" encodedContentRuleList:rules
		completionHandler:^(WKContentRuleList *list, NSError *e) {
			if (list) [view.configuration.userContentController addContentRuleList:list];
			else NSLog(@"Strongroom: no content rules: %@", e);
			then();
		}];
}

static void decide(id self, SEL _cmd, WKWebView *view, WKNavigationAction *action, void (^answer)(WKNavigationActionPolicy)) {
	if ([action.request.URL.scheme isEqualToString:@"wails"])
		closeLeaks(view, ^{ answer(WKNavigationActionPolicyAllow); });
	else
		answer(WKNavigationActionPolicyCancel);
}

static bool refuseOtherPages(void) {
	return class_addMethod(NSClassFromString(@"WebviewWindowDelegate"),
		@selector(webView:decidePolicyForNavigationAction:decisionHandler:), (IMP)decide, "v@:@@@?");
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// board is the clipboard. Tests use one with a name of its own.
type board struct{ name string }

func newBoard() board { return board{} }

func (b board) c() *C.char {
	if b.name == "" {
		return nil
	}
	return C.CString(b.name)
}

func (b board) Put(secret string) (int64, error) {
	name := b.c()
	defer C.free(unsafe.Pointer(name))
	mark := C.putSecret(name, (*C.char)(unsafe.Pointer(unsafe.StringData(secret))), C.size_t(len(secret)))
	if mark < 0 {
		return 0, errors.New("could not write to the clipboard")
	}
	return int64(mark), nil
}

func (b board) Clear(mark int64) error {
	name := b.c()
	defer C.free(unsafe.Pointer(name))
	C.clearSecret(name, C.longlong(mark))
	return nil
}

// refuseNavigation keeps the window on the app's own pages. Wails would follow
// any link, so this answers a question that its web view delegate leaves open.
// It has to run before the window is made.
func refuseNavigation() error {
	if !C.refuseOtherPages() {
		return errors.New("could not keep the window from leaving the app")
	}
	return nil
}
