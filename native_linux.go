//go:build linux && !server

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include <gtk/gtk.h>
#include <webkit/webkit.h>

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

// focus has Tab start over in the page after its last control. WebKit has a text
// field of its own in the view, to make sense of keys, and Tab would end up in
// there, with no way out.
static gboolean focus(GtkWidget *view, GtkDirectionType direction) {
	return !gtk_widget_is_focus(view) && gtk_widget_grab_focus(view);
}

static void changeViews(void) {
	WebKitWebViewClass *class = g_type_class_ref(WEBKIT_TYPE_WEB_VIEW); // kept, so the changes stay
	class->decide_policy = decide;
	GTK_WIDGET_CLASS(class)->focus = focus;
}

// withdraw puts nothing in the place of what WebKit offers. Without any content
// WebKit would take away the selection itself, and nobody could copy a name.
static void withdraw(GdkClipboard *primary, gpointer nothing) {
	if (gdk_clipboard_is_local(primary) && gdk_clipboard_get_content(primary) != nothing)
		gdk_clipboard_set_content(primary, nothing);
}

// keepSelections stops WebKit from handing out whatever is selected. A click
// with the middle button would paste it in any app, also a secret that is shown
// here: without the mark for clipboard managers, and long after it is hidden.
// GTK tells us before it answers another app, so nobody gets to see it.
static void keepSelections(void) {
	g_signal_connect(gdk_display_get_primary_clipboard(gdk_display_get_default()), "changed", G_CALLBACK(withdraw),
		gdk_content_provider_new_union(NULL, 0));
}

static void setTheme(gboolean dark) {
	g_object_set(gtk_settings_get_default(), "gtk-application-prefer-dark-theme", dark, NULL);
}
*/
import "C"

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/IstvanCsVarga/strongroom/internal/clipboard/linux"
)

type board = *linux.Board

func newBoard() board { return new(linux.Board) }

// refuseNavigation keeps the window on the app's own pages. Wails would follow
// any link. It has to run on GTK's thread before the window is made.
func refuseNavigation() error {
	C.changeViews()
	C.keepSelections()
	return nil
}

// setTheme does for the title bar, the dialogs and the page what GTK leaves to
// each app: only libadwaita asks the desktop whether it is dark.
func setTheme(_ *application.WebviewWindow, _ string, dark bool) {
	var d C.gboolean
	if dark {
		d = C.TRUE
	}
	C.setTheme(d)
}
