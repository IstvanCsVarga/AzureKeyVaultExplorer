//go:build !server

package pressing

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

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
	tools bool
	find  = syscall.NewCallback(func(h w32.HWND, _ uintptr) uintptr {
		tools = tools || strings.HasPrefix(w32.GetWindowText(h), "DevTools")
		return 1
	})
)

func key(name string) error {
	if _, process := w32.GetWindowThreadProcessId(w32.GetForegroundWindow()); process != os.Getpid() {
		return errors.New("the keyboard belongs to another program")
	}
	plain, control := strings.CutPrefix(name, "mod+")
	code, ok := map[string]byte{"a": 'A', "b": 'B', "v": 'V', "w": 'W', "BackSpace": w32.VK_BACK, "Tab": w32.VK_TAB, "F12": w32.VK_F12}[plain]
	if !ok {
		return fmt.Errorf("there is no key %q", name)
	}
	const up = 2 // KEYEVENTF_KEYUP
	if control {
		w32.KeybdEvent(w32.VK_CONTROL, 0, 0, 0)
		defer w32.KeybdEvent(w32.VK_CONTROL, 0, up, 0)
	}
	w32.KeybdEvent(code, 0, 0, 0)
	w32.KeybdEvent(code, 0, up, 0)
	return nil
}

func paste(text string) bool {
	return w32.SetClipboardText(text) == nil && key("mod+v") == nil
}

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

func press(label string, how int) (string, bool) {
	h, title := dialog(true)
	if h == 0 || how == nothing {
		return title, h != 0
	}
	works := how == force
	w32.EnumChildWindows(h, func(child w32.HWND, _ w32.LPARAM) w32.LRESULT {
		works = works || w32.GetWindowText(child) == label && w32.IsWindowEnabled(child)
		return 1
	})
	if !works {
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

// offers knows of nothing here. The test asks the clipboards instead.
func offers() string { return "" }

// inspector presses the key for it. Another process shows the tools then.
func inspector() bool {
	if err := key("F12"); err != nil {
		return true // nobody knows
	}
	time.Sleep(2 * time.Second)
	tools = false
	w32.EnumWindows(find, 0)
	return tools
}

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
