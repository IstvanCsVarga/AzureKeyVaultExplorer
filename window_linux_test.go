//go:build demo && !server

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// testBoard is the one and only clipboard, so the test does not run where
// somebody may need it.
func testBoard(string) board { return newBoard() }

func needClipboard(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("set CI=1 if nobody needs the clipboard")
	}
}

// clipboardText asks the X server, like any other app. There may be no text. In
// GNOME's Wayland session it has what the rest of the desktop has.
func clipboardText(*testing.T, string) string {
	time.Sleep(time.Second) // for a desktop that brings the last text back
	out, _ := exec.Command("xclip", "-selection", "clipboard", "-out").Output()
	return string(out)
}

// webFolders is where the web view keeps its files.
func webFolders() []string {
	const name = "io.github.istvancsvarga.strongroom.demo"
	cache, _ := os.UserCacheDir()
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, _ := os.UserHomeDir()
		data = filepath.Join(home, ".local/share")
	}
	return []string{filepath.Join(cache, name), filepath.Join(data, name)}
}

// selectedText is what a click with the middle button would paste.
func selectedText() string {
	out, _ := exec.Command("xclip", "-selection", "primary", "-out").Output()
	return string(out)
}

// desktop is a stand-in for the service that tells apps how a desktop looks.
type desktop struct {
	bus  *dbus.Conn
	look atomic.Uint32
}

const dark, light = 1, 2

func (d *desktop) Read(namespace, key string) (dbus.Variant, *dbus.Error) {
	if namespace != "org.freedesktop.appearance" || key != "color-scheme" {
		return dbus.Variant{}, dbus.NewError("org.freedesktop.portal.Error.NotFound", nil)
	}
	return dbus.MakeVariant(dbus.MakeVariant(d.look.Load())), nil
}

func (d *desktop) set(t *testing.T, look uint32) {
	d.look.Store(look)
	if err := d.bus.Emit("/org/freedesktop/portal/desktop", "org.freedesktop.portal.Settings.SettingChanged",
		"org.freedesktop.appearance", "color-scheme", dbus.MakeVariant(look)); err != nil {
		t.Error(err)
	}
}

// Older versions of GTK do not ask the desktop whether it is dark. Newer ones do,
// also if the user has chosen something else for this app.
func TestTheWindowFollowsTheDesktop(t *testing.T) {
	skip, flags := t.Skipf, dbus.NameFlagDoNotQueue
	if os.Getenv("CI") != "" {
		skip, flags = t.Fatalf, flags|dbus.NameFlagReplaceExisting
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		skip("no session bus: %v", err)
	}
	defer bus.Close()
	d := &desktop{bus: bus}
	d.look.Store(dark)
	if err := bus.Export(d, "/org/freedesktop/portal/desktop", "org.freedesktop.portal.Settings"); err != nil {
		t.Fatal(err)
	}
	if got, err := bus.RequestName("org.freedesktop.portal.Desktop", flags); err != nil || got != dbus.RequestNameReplyPrimaryOwner {
		skip("this desktop has a service of its own: %v, %v", got, err)
	}
	said, quit := watch(t, "theme", "", func(name string) {
		switch name {
		case "look 1", "look 4":
			d.set(t, light)
		case "look 2":
			d.set(t, dark)
		}
	})
	defer quit()
	for name, want := range map[string]string{
		"look 1": "dark", "look 2": "light", "look 3": "dark",
		"look 4": "light", // chosen on a dark desktop
		"look 5": "dark",  // chosen on a light one
	} {
		if said[name] != want {
			t.Errorf("%s: %q, want %q", name, said[name], want)
		}
	}
}
