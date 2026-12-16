//go:build !server

// Package pressing answers the app's own dialogs and presses keys like a user
// would. Only tests may import it.
package pressing

import (
	"fmt"
	"time"
)

// Button waits for a question with such a button, presses it, and returns what
// the question says.
func Button(label string) (string, error) {
	return wait(fmt.Sprintf("question with %q", label), func() (string, bool) { return press(label) })
}

// Return waits for a question and answers it with the Return key alone.
func Return() error {
	_, err := wait("question", func() (string, bool) { return "", pressReturn() })
	return err
}

// SaveIn has every dialog for saving a file start in a folder. Call it before
// the first one, because such a dialog would save to one of the user's folders.
func SaveIn(folder string) { saveIn(folder) }

// Save waits for a dialog for saving a file and answers it. It returns what the
// dialog says and, in the last line, where it would save the file.
func Save(yes bool) (string, error) {
	return wait("dialog for saving", func() (string, bool) { return save(yes) })
}

// Key presses a key of the keyboard, but only if the app's window would get it:
// "a", "b", "w", "BackSpace" or "Tab", also with "mod+", which is the key that
// shortcuts start with.
func Key(name string) error { return key(name) }

// Offers returns what other programs of the system are given, or may work with,
// because it is selected in the window.
func Offers() string { return offers() }

func wait(what string, try func() (string, bool)) (string, error) {
	for range 200 {
		if text, ok := try(); ok {
			return text, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return "", fmt.Errorf("there was no %s", what)
}
