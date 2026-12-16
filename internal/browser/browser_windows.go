// Package browser opens the sign-in page for Microsoft's login library.
package browser

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// OpenURL shows url in the user's browser. Tests replace it.
var OpenURL = func(url string) error {
	address, err := windows.UTF16PtrFromString(url)
	if err == nil {
		err = windows.ShellExecute(0, nil, address, nil, nil, windows.SW_SHOWNORMAL)
	}
	if err != nil {
		return fmt.Errorf("could not open the browser: %w", err)
	}
	return nil
}
