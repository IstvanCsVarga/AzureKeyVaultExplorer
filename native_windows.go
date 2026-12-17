//go:build windows && !server

package main

import (
	"errors"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

var (
	user32                     = windows.NewLazySystemDLL("user32.dll")
	createWindowEx             = user32.NewProc("CreateWindowExW")
	destroyWindow              = user32.NewProc("DestroyWindow")
	openClipboard              = user32.NewProc("OpenClipboard")
	closeClipboard             = user32.NewProc("CloseClipboard")
	emptyClipboard             = user32.NewProc("EmptyClipboard")
	setClipboardData           = user32.NewProc("SetClipboardData")
	getClipboardOwner          = user32.NewProc("GetClipboardOwner")
	getClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	registerClipboardFormat    = user32.NewProc("RegisterClipboardFormatW")
	getLastActivePopup         = user32.NewProc("GetLastActivePopup")

	kernel32     = windows.NewLazySystemDLL("kernel32.dll")
	globalAlloc  = kernel32.NewProc("GlobalAlloc")
	globalFree   = kernel32.NewProc("GlobalFree")
	globalLock   = kernel32.NewProc("GlobalLock")
	globalUnlock = kernel32.NewProc("GlobalUnlock")
	moveMemory   = kernel32.NewProc("RtlMoveMemory")
)

const (
	unicodeText = 13          // CF_UNICODETEXT
	moveable    = 0x0002      // GMEM_MOVEABLE
	messageOnly = ^uintptr(2) // HWND_MESSAGE
)

// board is the clipboard.
type board struct{}

func newBoard() board { return board{} }

func (board) Put(secret string) (mark int64, err error) {
	text, err := windows.UTF16FromString(secret)
	if err != nil {
		return 0, errors.New("the secret contains a zero character, which Windows cannot copy")
	}
	err = withClipboard(func(window uintptr) error {
		if ok, _, err := emptyClipboard.Call(); ok == 0 {
			return err
		}
		// Windows keeps what carries these out of the clipboard history and off
		// the user's other devices, and clipboard managers skip it. They come
		// first, so the secret is never there without them.
		for _, name := range []string{
			"ExcludeClipboardContentFromMonitorProcessing",
			"CanIncludeInClipboardHistory",
			"CanUploadToCloudClipboard",
		} {
			format, _, err := registerClipboardFormat.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))))
			if format == 0 {
				return err
			}
			if err := put(format, make([]uint16, 2)); err != nil { // a DWORD, 0
				return err
			}
		}
		if err := put(unicodeText, text); err != nil {
			emptyClipboard.Call()
			return err
		}
		return nil
	}, func(window uintptr) {
		n, _, _ := getClipboardSequenceNumber.Call()
		// If somebody else has copied something by now, that number is theirs,
		// and there is nothing left to clear.
		if owner, _, _ := getClipboardOwner.Call(); owner == window {
			mark = int64(n)
		}
	})
	if err != nil {
		return 0, fmt.Errorf("could not write to the clipboard: %w", err)
	}
	return mark, nil
}

func (board) Clear(mark int64) error {
	err := withClipboard(func(uintptr) error {
		if n, _, _ := getClipboardSequenceNumber.Call(); int64(n) != mark {
			return nil
		}
		if ok, _, err := emptyClipboard.Call(); ok == 0 {
			return err
		}
		return nil
	}, func(uintptr) {})
	if err != nil {
		return fmt.Errorf("could not clear the clipboard: %w", err)
	}
	return nil
}

func (board) Has(mark int64) bool {
	n, _, _ := getClipboardSequenceNumber.Call()
	return int64(n) == mark
}

// withClipboard calls do while no other app can use the clipboard, and then
// once they can. Windows wants a window for this, and everything on one thread.
func withClipboard(do func(window uintptr) error, then func(window uintptr)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	window, _, err := createWindowEx.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("STATIC"))),
		0, 0, 0, 0, 0, 0, messageOnly, 0, 0, 0)
	if window == 0 {
		return err
	}
	defer destroyWindow.Call(window)

	// Another app may be using it, which never takes long.
	for try := 0; ; try++ {
		ok, _, err := openClipboard.Call(window)
		if ok != 0 {
			break
		}
		if try == 100 {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	err = do(window)
	closeClipboard.Call()
	if err == nil {
		then(window)
	}
	return err
}

// put hands a copy of data to the clipboard.
func put(format uintptr, data []uint16) error {
	size := uintptr(len(data)) * 2
	memory, _, err := globalAlloc.Call(moveable, size)
	if memory == 0 {
		return err
	}
	at, _, err := globalLock.Call(memory)
	if at == 0 {
		globalFree.Call(memory)
		return err
	}
	moveMemory.Call(at, uintptr(unsafe.Pointer(&data[0])), size)
	globalUnlock.Call(memory)
	if ok, _, err := setClipboardData.Call(format, memory); ok == 0 {
		globalFree.Call(memory)
		return err
	}
	return nil // the memory belongs to Windows now
}

// refuseNavigation has nothing to do here: the app's page refuses to be left,
// and run starts the web view without any way to other pages.
func refuseNavigation() error { return nil }

// switchButton turns the button for yes of the window's question on or off. It
// returns false if there is no question.
func switchButton(window *application.WebviewWindow, _ string, on bool) bool {
	const (
		enableButton = 0x0400 + 111 // TDM_ENABLE_BUTTON
		first        = 1000         // what Wails calls it
	)
	owner := uintptr(window.NativeWindow())
	question, _, _ := getLastActivePopup.Call(owner)
	if question == 0 || question == owner {
		return false
	}
	var to uintptr
	if on {
		to = 1
	}
	w32.SendMessage(question, enableButton, first, to)
	return true
}

// setTheme has the title bar look like the page. A new window is made that way.
func setTheme(window *application.WebviewWindow, _ string, dark bool) {
	if window != nil && w32.SupportsThemes() && !w32.IsCurrentlyHighContrastMode() {
		w32.SetTheme(uintptr(window.NativeWindow()), dark)
	}
}
