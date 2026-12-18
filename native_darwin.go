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

static bool hasSecret(const char *name, long long mark) {
	@autoreleasepool {
		return pasteboard(name).changeCount == mark;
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

// keepText stops macOS from handing what is selected or typed to other programs,
// and some of those to other computers: the Services menu, Writing Tools and
// Look Up. It could be a secret, and the page is not asked about it.
static void keepText(void) {
	// A web view keeps the settings that it is made with, and Wails has no option
	// for this one. But it always sets this.
	Class settings = WKWebViewConfiguration.class;
	SEL serve = @selector(setURLSchemeHandler:forURLScheme:);
	void (*served)(id, SEL, id, id) = (void *)class_getMethodImplementation(settings, serve);
	class_replaceMethod(settings, serve, imp_implementationWithBlock(^(WKWebViewConfiguration *c, id handler, id scheme) {
		// By name, because the header hides it from apps that run on older systems as well.
		if (@available(macOS 15, *)) [c setValue:@(NSWritingToolsBehaviorNone) forKey:@"writingToolsBehavior"];
		served(c, serve, handler, scheme);
	}), "v@:@@");

	// The view offers them all the same, for selected text.
	Class views = WKWebView.class;
	SEL tools = @selector(showWritingTools:), offer = @selector(validateUserInterfaceItem:);
	BOOL (*offered)(id, SEL, id) = (void *)class_getMethodImplementation(views, offer);
	class_replaceMethod(views, offer, imp_implementationWithBlock(^BOOL(id view, id<NSValidatedUserInterfaceItem> item) {
		return item.action != tools && offered(view, offer, item);
	}), "B@:@");
	SEL send = @selector(validRequestorForSendType:returnType:);
	id (*sender)(id, SEL, id, id) = (void *)class_getMethodImplementation(views, send);
	class_replaceMethod(views, send, imp_implementationWithBlock(^id(id view, NSString *sent, NSString *returned) {
		return sent.length ? nil : sender(view, send, sent, returned);
	}), "@@:@@");
	id nothing = ^(id view, id from) {};
	class_replaceMethod(views, tools, imp_implementationWithBlock(nothing), "v@:@");
	class_replaceMethod(views, @selector(quickLookWithEvent:), imp_implementationWithBlock(nothing), "v@:@");
}

// switchButton turns a button of the window's question on or off. It returns
// false if there is no question, or only the last one on its way out.
static bool switchButton(void *window, const char *label, bool on) {
	static __weak NSWindow *last;
	NSWindow *question = ((__bridge NSWindow *)window).attachedSheet;
	if (!question || (!on && question == last)) return false;
	NSMutableArray<NSView *> *views = [NSMutableArray arrayWithObject:question.contentView];
	for (NSUInteger i = 0; i < views.count; i++) {
		NSButton *button = (NSButton *)views[i];
		if ([button isKindOfClass:NSButton.class] && [button.title isEqualToString:@(label)]) {
			button.enabled = on;
			last = question;
			return true;
		}
		[views addObjectsFromArray:views[i].subviews];
	}
	return false;
}

static void setTheme(bool chosen, bool dark) {
	NSApp.appearance = chosen ? [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua] : nil;
}
*/
import "C"

import (
	"errors"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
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

func (b board) Has(mark int64) bool {
	name := b.c()
	defer C.free(unsafe.Pointer(name))
	return bool(C.hasSecret(name, C.longlong(mark)))
}

// refuseNavigation keeps the window on the app's own pages. Wails would follow
// any link, so this answers a question that its web view delegate leaves open.
// It has to run before the window is made.
func refuseNavigation() error {
	if !C.refuseOtherPages() {
		return errors.New("could not keep the window from leaving the app")
	}
	C.keepText()
	return nil
}

func switchButton(window *application.WebviewWindow, label string, on bool) (found bool) {
	l := C.CString(label)
	defer C.free(unsafe.Pointer(l))
	application.InvokeSync(func() { found = bool(C.switchButton(window.NativeWindow(), l, C.bool(on))) })
	return found
}

// setTheme has the dialogs look like the page. If the user has not chosen,
// macOS does that by itself.
func setTheme(_ *application.WebviewWindow, theme string, dark bool) {
	C.setTheme(theme != "system", C.bool(dark))
}

// A line to try the checks with. Not for merging.
