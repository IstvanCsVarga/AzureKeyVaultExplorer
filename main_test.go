package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The server tag makes Wails serve the app to everyone who can reach the port.
func TestServerModeNeedsTheDemo(t *testing.T) {
	out, err := exec.Command("go", "build", "-tags", "server", "-o", os.DevNull, ".").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "the_server_tag_needs_the_demo_tag") {
		t.Errorf("building with the server tag gave %v and\n%s", err, out)
	}
}

// A window that is white for a moment hurts the eyes at night.
func TestTheWindowStartsInItsOwnColour(t *testing.T) {
	white, black := application.NewRGB(0xff, 0xff, 0xff), application.NewRGB(0x15, 0x19, 0x1a)
	for _, tt := range []struct {
		theme string
		dark  bool // the system
		want  application.RGBA
	}{
		{"system", false, white}, {"system", true, black},
		{"light", true, white}, {"dark", false, black},
	} {
		if got := windowOptions(isDark(tt.theme, tt.dark)).BackgroundColour; got != tt.want {
			t.Errorf("%s, system dark %v: got %v, want %v", tt.theme, tt.dark, got, tt.want)
		}
	}
	// The page paints over it, so both have to be the same.
	css, err := os.ReadFile("frontend/src/style.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, colour := range []string{"--bg: #ffffff;", "--bg: #15191a;"} {
		if !strings.Contains(string(css), colour) {
			t.Errorf("the page has no %q", colour)
		}
	}
}
