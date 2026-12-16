package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The server tag makes Wails serve the app to everyone who can reach the port.
func TestServerModeNeedsTheDemo(t *testing.T) {
	out, err := exec.Command("go", "build", "-tags", "server", "-o", os.DevNull, ".").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "the_server_tag_needs_the_demo_tag") {
		t.Errorf("building with the server tag gave %v and\n%s", err, out)
	}
}
