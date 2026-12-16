//go:build darwin && !server

package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"testing"
	"time"
)

type pasteboard struct {
	Types []string
	Text  *string
	Other *string
}

// look reads a clipboard from another process, the way other apps do.
func look(t *testing.T, name string) pasteboard {
	t.Helper()
	out, err := exec.Command("osascript", "-l", "JavaScript", "-e", fmt.Sprintf(`
		ObjC.import("AppKit")
		const b = $.NSPasteboard.pasteboardWithName(%q)
		JSON.stringify({types: ObjC.deepUnwrap(b.types) || [], text: ObjC.unwrap(b.stringForType("public.utf8-plain-text"))})`, name)).Output()
	if err != nil {
		t.Fatal(err)
	}
	var p pasteboard
	if err := json.Unmarshal(out, &p); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	return p
}

func TestSecretsAreMarkedOnTheClipboard(t *testing.T) {
	b := board{name: fmt.Sprintf("strongroom-test-%d", time.Now().UnixNano())}
	for _, secret := range []string{"hunter2", "pässwörd 🔑\nline two", "with\x00zero", ""} {
		mark, err := b.Put(secret)
		if err != nil {
			t.Fatalf("%q: %v", secret, err)
		}
		got := look(t, b.name)
		if got.Text == nil || *got.Text != secret {
			t.Errorf("another app would paste %v, want %q", got.Text, secret)
		}
		for _, marker := range []string{"org.nspasteboard.ConcealedType", "org.nspasteboard.TransientType"} {
			if !slices.Contains(got.Types, marker) {
				t.Errorf("%q lacks %s: %v", secret, marker, got.Types)
			}
		}
		if !b.Has(mark) {
			t.Errorf("says that %q is gone", secret)
		}
		b.Clear(mark)
		if got := look(t, b.name); len(got.Types) != 0 || b.Has(mark) {
			t.Errorf("still there after clearing: %v, %t", got.Types, b.Has(mark))
		}
	}
}

func TestClearLeavesLaterCopiesAlone(t *testing.T) {
	b := board{name: fmt.Sprintf("strongroom-test-%d", time.Now().UnixNano())}
	first, err := b.Put("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.Put("second")
	if err != nil {
		t.Fatal(err)
	}
	b.Clear(first)
	if got := look(t, b.name); got.Text == nil || *got.Text != "second" || b.Has(first) || !b.Has(second) {
		t.Errorf("the second copy is gone: %v, or says so: %t, %t", got.Text, b.Has(first), b.Has(second))
	}
	b.Clear(second)
}

// If Wails starts to decide about navigation itself, this fails, and the app
// would not start. Then check what Wails allows, and drop refuseNavigation.
func TestNavigationCanBeRefused(t *testing.T) {
	if err := refuseNavigation(); err != nil {
		t.Error(err)
	}
}
