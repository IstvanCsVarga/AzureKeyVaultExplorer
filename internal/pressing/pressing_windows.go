//go:build !server

package pressing

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

const (
	clickButton = 0x0400 + 102 // TDM_CLICK_BUTTON
	firstButton = 1000         // what Wails calls it
	ok, cancel  = 1, 2
)

var (
	folder string
	seen   w32.HWND
	look   = syscall.NewCallback(func(h w32.HWND, _ uintptr) uintptr {
		if _, process := w32.GetWindowThreadProcessId(h); process == os.Getpid() && w32.IsWindowVisible(h) && w32.GetClassName(h) == "#32770" {
			seen = h
			return 0
		}
		return 1
	})
)

// dialog returns the app's open dialog and its title. Questions end like one.
// The rest of their text is not for other programs to see.
func dialog(question bool) (w32.HWND, string) {
	seen = 0
	w32.EnumWindows(look, 0)
	if seen == 0 {
		return 0, ""
	}
	title := w32.GetWindowText(seen)
	if strings.HasSuffix(title, "?") != question {
		return 0, ""
	}
	return seen, title
}

func press(label string) (string, bool) {
	h, title := dialog(true)
	if h == 0 {
		return "", false
	}
	button := uintptr(firstButton)
	if label == "Cancel" {
		button++
	}
	w32.PostMessage(h, clickButton, button, 0)
	return title, true
}

func pressReturn() bool {
	h, _ := dialog(true)
	return h != 0 && w32.PostMessage(h, w32.WM_KEYDOWN, w32.VK_RETURN, 0)
}

func saveIn(to string) { folder = to }

func save(yes bool) (string, bool) {
	h, title := dialog(false)
	if h == 0 {
		return "", false
	}
	var name w32.HWND
	w32.EnumChildWindows(h, func(child w32.HWND, _ w32.LPARAM) w32.LRESULT {
		if w32.GetClassName(child) == "Edit" && w32.IsWindowVisible(child) {
			name = child
			return 0
		}
		return 1
	})
	if name == 0 {
		return "", false
	}
	path := filepath.Join(folder, filepath.Base(w32.GetWindowText(name)))
	w32.SetWindowText(name, path)
	button := uintptr(cancel)
	if yes {
		button = ok
	}
	w32.PostMessage(h, w32.WM_COMMAND, button, 0)
	return title + "\n" + path, true
}
