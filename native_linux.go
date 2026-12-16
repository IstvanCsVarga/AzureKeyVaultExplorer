//go:build linux && !server

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include <stdint.h>
#include <gtk/gtk.h>
#include <webkit/webkit.h>

static GdkContentProvider *copied; // what Strongroom put on the clipboard last
static int64_t copies;

static gboolean offer(const char *text) {
	GdkContentProvider *parts[2];
	parts[0] = gdk_content_provider_new_typed(G_TYPE_STRING, text);
	// Clipboard managers skip what carries this. KDE came up with it.
	GBytes *hint = g_bytes_new_static("secret", 6);
	parts[1] = gdk_content_provider_new_for_bytes("x-kde-passwordManagerHint", hint);
	g_bytes_unref(hint);
	GdkContentProvider *all = gdk_content_provider_new_union(parts, 2);
	gboolean ok = gdk_clipboard_set_content(gdk_display_get_clipboard(gdk_display_get_default()), all);
	if (ok) g_set_object(&copied, all); // else the last one is still there
	g_object_unref(all);
	return ok;
}

static int64_t putSecret(const char *secret) {
	return offer(secret) ? ++copies : -1;
}

static void clearSecret(int64_t mark) {
	GdkClipboard *c = gdk_display_get_clipboard(gdk_display_get_default());
	if (mark != copies || !copied || gdk_clipboard_get_content(c) != copied) return;
	// GNOME brings the last text back if the clipboard is emptied or the app
	// quits, so leave it nothing but an empty one.
	offer("");
}

static void addRules(GObject *store, GAsyncResult *result, gpointer decision) {
	GError *e = NULL;
	WebKitUserContentFilter *rules =
		webkit_user_content_filter_store_save_finish(WEBKIT_USER_CONTENT_FILTER_STORE(store), result, &e);
	if (rules) {
		WebKitWebView *view = g_object_get_data(store, "view");
		webkit_user_content_manager_add_filter(webkit_web_view_get_user_content_manager(view), rules);
		webkit_user_content_filter_unref(rules);
	} else {
		g_printerr("Strongroom: no content rules: %s\n", e->message);
		g_error_free(e);
	}
	webkit_policy_decision_use(decision);
	g_object_unref(decision);
}

// closeLeaks blocks what could reach other computers in spite of the page's
// content security policy: WebRTC, early connections, and name lookups. Then
// the page may load.
static void closeLeaks(WebKitWebView *view, WebKitPolicyDecision *decision) {
	WebKitFeatureList *all = webkit_settings_get_all_features();
	for (gsize i = 0; i < webkit_feature_list_get_length(all); i++) {
		WebKitFeature *feature = webkit_feature_list_get(all, i);
		const char *name = webkit_feature_get_identifier(feature);
		if (g_str_equal(name, "PeerConnectionEnabled") || g_str_equal(name, "LinkPreconnect"))
			webkit_settings_set_feature_enabled(webkit_web_view_get_settings(view), feature, FALSE);
	}
	webkit_feature_list_unref(all);

	static const char text[] = "[{\"trigger\": {\"url-filter\": \".*\"}, \"action\": {\"type\": \"block\"}},"
		"{\"trigger\": {\"url-filter\": \"^wails://\"}, \"action\": {\"type\": \"ignore-previous-rules\"}}]";
	GBytes *rules = g_bytes_new_static(text, sizeof text - 1);
	char *folder = g_build_filename(g_get_user_cache_dir(), "Strongroom", NULL);
	WebKitUserContentFilterStore *store = webkit_user_content_filter_store_new(folder);
	g_object_set_data_full(G_OBJECT(store), "view", g_object_ref(view), g_object_unref);
	webkit_user_content_filter_store_save(store, "only-the-app", rules, NULL, addRules, g_object_ref(decision));
	g_object_unref(store);
	g_free(folder);
	g_bytes_unref(rules);
}

static gboolean decide(WebKitWebView *view, WebKitPolicyDecision *decision, WebKitPolicyDecisionType type) {
	if (type == WEBKIT_POLICY_DECISION_TYPE_RESPONSE) return FALSE;
	WebKitNavigationAction *action =
		webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(decision));
	const char *uri = webkit_uri_request_get_uri(webkit_navigation_action_get_request(action));
	if (type == WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION && uri && g_str_has_prefix(uri, "wails://"))
		closeLeaks(view, decision);
	else
		webkit_policy_decision_ignore(decision);
	return TRUE;
}

static void refuseOtherPages(void) {
	WebKitWebViewClass *class = g_type_class_ref(WEBKIT_TYPE_WEB_VIEW); // kept, so the change stays
	class->decide_policy = decide;
}
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// board is the clipboard. GTK wants to be called on its own thread. Nothing
// here waits for that thread once the app is closing, because it may then be
// waiting for the clipboard in turn.
type board struct{}

func newBoard() board { return board{} }

func (board) Put(secret string) (int64, error) {
	if strings.ContainsRune(secret, 0) {
		return 0, errors.New("the secret contains a zero character, which other apps could not paste")
	}
	closing := application.Get().Context()
	mark := make(chan int64, 1)
	application.InvokeAsync(func() {
		if closing.Err() != nil {
			return
		}
		text := C.CString(secret)
		defer C.free(unsafe.Pointer(text))
		mark <- int64(C.putSecret(text))
	})
	select {
	case m := <-mark:
		if m < 0 {
			return 0, errors.New("could not write to the clipboard")
		}
		return m, nil
	case <-closing.Done():
		return 0, errors.New("Strongroom is closing")
	}
}

func (board) Clear(mark int64) error {
	application.InvokeAsync(func() { C.clearSecret(C.int64_t(mark)) })
	return nil
}

// refuseNavigation keeps the window on the app's own pages. Wails would follow
// any link. It has to run on GTK's thread before the window is made.
func refuseNavigation() error {
	C.refuseOtherPages()
	return nil
}
