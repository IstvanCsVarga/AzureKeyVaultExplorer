//go:build !windows

// Package browser opens the sign-in page for Microsoft's login library. The
// original waits until the program it starts has ended. On some Linux desktops
// that is the browser itself, so the sign-in would only go on once the user
// closes it.
package browser

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

// OpenURL shows url in the user's browser. Tests replace it.
var OpenURL = func(url string) error {
	openers := []string{"xdg-open", "x-www-browser", "www-browser"}
	if runtime.GOOS == "darwin" {
		openers = []string{"open"}
	}
	for _, name := range openers {
		if opener, err := exec.LookPath(name); err == nil {
			return start(exec.Command(opener, url))
		}
	}
	return errors.New("could not open the browser: there is none, or it cannot be found")
}

// start waits a little, because an opener that fails does so right away.
func start(opener *exec.Cmd) error {
	// Interrupting Strongroom in a terminal must not close the browser.
	opener.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := opener.Start(); err != nil {
		return fmt.Errorf("could not open the browser: %w", err)
	}
	ended := make(chan error, 1)
	go func() { ended <- opener.Wait() }()
	select {
	case err := <-ended:
		if err != nil {
			return fmt.Errorf("could not open the browser: %s: %w", opener.Path, err)
		}
	case <-time.After(2 * time.Second):
	}
	return nil
}
