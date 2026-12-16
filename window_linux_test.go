//go:build demo && !server

package main

import (
	"os"
	"os/exec"
	"testing"
)

// testBoard is the one and only clipboard, so the test does not run where
// somebody may need it.
func testBoard(string) board { return board{} }

func needClipboard(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("set CI=1 if nobody needs the clipboard")
	}
}

// clipboardText asks the X server, like any other app. There may be no text.
func clipboardText(*testing.T, string) string {
	out, _ := exec.Command("xclip", "-selection", "clipboard", "-out").Output()
	return string(out)
}
