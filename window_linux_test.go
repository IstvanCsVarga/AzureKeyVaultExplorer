//go:build demo && !server

package main

import (
	"os"
	"os/exec"
	"testing"
	"time"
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

// selectedText is what a click with the middle button would paste.
func selectedText() string {
	out, _ := exec.Command("xclip", "-selection", "primary", "-out").Output()
	return string(out)
}
