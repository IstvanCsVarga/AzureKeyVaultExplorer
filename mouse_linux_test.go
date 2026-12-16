//go:build demo && !server

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// needMouse is about X11. Wayland keeps programs from using the mouse.
func needMouse(t *testing.T) {
	needClipboard(t)
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		t.Skip("nothing can click here")
	}
}

func xdotool(t *testing.T, script string) {
	if out, err := exec.Command("bash", "-c", script).CombinedOutput(); err != nil {
		t.Errorf("%s: %s, %v", script, out, err)
	}
}

// A script in the page can ask for something between the two clicks of a double
// click, and they can be where the button for yes is going to be. Nobody can
// have read the question by the second one.
func TestADoubleClickIsNoAnswer(t *testing.T) {
	needMouse(t)
	said, quit := watch(t, "double", "", func(name string) {
		switch name {
		case "click on yes": // it is on the right of the two in the middle of the last line
			if title, err := exec.Command("xdotool", "getactivewindow", "getwindowname").Output(); string(title) != "Strongroom\n" {
				t.Errorf("the question's window is called %q, %v", title, err)
			}
			xdotool(t, `w=$(xdotool getactivewindow) && eval "$(xdotool getwindowgeometry --shell $w)" &&
				xdotool mousemove --window $w $((WIDTH / 2 + 42)) $((HEIGHT - 40)) sleep 0.2 click 1`)
		case "double click": // nobody holds the mouse quite still
			xdotool(t, "xdotool click 1 sleep 0.15 mousemove_relative 1 0 click 1")
		}
	})
	defer quit()
	for name, want := range map[string]string{"after two seconds": `"no-role"`, "by a double click": "not answered", "after that": `"no-role"`} {
		if !strings.Contains(said[name], want) {
			t.Errorf("%s: %q, want %q", name, said[name], want)
		}
	}
}

// A password field has no line breaks of its own. The middle button inserts
// what is selected in another app, and not what is on the clipboard.
func TestSecretsArriveAsTheyWere(t *testing.T) {
	needMouse(t)
	texts := map[string]string{
		"primary":   "-----BEGIN KEY-----\nabc\n-----END KEY-----\n",
		"clipboard": "\tDear Bob,\r\nthis is \u201cprivate\u201d \U0001f511\r\n",
	}
	for selection, text := range texts {
		in := exec.Command("xclip", "-selection", selection, "-in")
		in.Stdin = strings.NewReader(text)
		if err := in.Run(); err != nil {
			t.Fatal(err)
		}
	}
	said, quit := watch(t, "paste", "", func(name string) {
		var x, y int
		if _, err := fmt.Sscanf(name, "middle button at %d %d", &x, &y); err == nil {
			xdotool(t, fmt.Sprintf("xdotool mousemove --window $(xdotool getactivewindow) %d %d sleep 0.2 click 2", x, y))
		} else if strings.HasPrefix(name, "keyboard at") {
			xdotool(t, "xdotool key ctrl+v")
		}
	})
	defer quit()
	for how, selection := range map[string]string{"middle button": "primary", "keyboard": "clipboard"} {
		var got string
		_ = json.Unmarshal([]byte(said[how]), &got)
		if want := strings.ReplaceAll(texts[selection], "\r\n", "\n"); got != want {
			t.Errorf("%s: got %q, want %q", how, got, want)
		}
	}
}
