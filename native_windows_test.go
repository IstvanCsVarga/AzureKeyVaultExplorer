//go:build windows && !server

package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	getClipboardData      = user32.NewProc("GetClipboardData")
	countClipboardFormats = user32.NewProc("CountClipboardFormats")
)

// look reads the clipboard like any other app. The numbers are what it says
// about itself, or -1.
func look(t *testing.T) (text string, numbers map[string]int, formats int) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for try := 0; ; try++ {
		ok, _, err := openClipboard.Call(0)
		if ok != 0 {
			break
		}
		if try == 100 {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer closeClipboard.Call()

	if memory, _, _ := getClipboardData.Call(unicodeText); memory != 0 {
		at, _, _ := globalLock.Call(memory)
		text = windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&at)))
		globalUnlock.Call(memory)
	}
	numbers = map[string]int{}
	for _, name := range []string{"ExcludeClipboardContentFromMonitorProcessing", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"} {
		numbers[name] = -1
		format, _, _ := registerClipboardFormat.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))))
		if memory, _, _ := getClipboardData.Call(format); memory != 0 {
			at, _, _ := globalLock.Call(memory)
			numbers[name] = int(**(**uint32)(unsafe.Pointer(&at)))
			globalUnlock.Call(memory)
		}
	}
	count, _, _ := countClipboardFormats.Call()
	return text, numbers, int(count)
}

// needClipboard skips a test that would destroy what someone has copied. Windows
// has only one clipboard.
func needClipboard(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("set CI=1 if nobody needs the clipboard")
	}
}

func TestSecretsAreMarkedOnTheClipboard(t *testing.T) {
	needClipboard(t)
	for _, secret := range []string{"hunter2", "pässwörd 🔑\nline two", ""} {
		mark, err := newBoard().Put(secret)
		if err != nil {
			t.Fatalf("%q: %v", secret, err)
		}
		text, numbers, _ := look(t)
		if text != secret {
			t.Errorf("another app would paste %q, want %q", text, secret)
		}
		for name, n := range numbers {
			if n != 0 {
				t.Errorf("%q: %s is %d", secret, name, n)
			}
		}
		if !newBoard().Has(mark) {
			t.Errorf("says that %q is gone", secret)
		}
		if err := newBoard().Clear(mark); err != nil {
			t.Error(err)
		}
		if text, _, formats := look(t); formats != 0 || newBoard().Has(mark) {
			t.Errorf("%d formats are still there after clearing, with the text %q", formats, text)
		}
	}
	if _, err := newBoard().Put("with\x00zero"); err == nil {
		t.Error("cut a secret short")
	}
}

func TestClearLeavesLaterCopiesAlone(t *testing.T) {
	needClipboard(t)
	first, err := newBoard().Put("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := newBoard().Put("second")
	if err != nil {
		t.Fatal(err)
	}
	if err := newBoard().Clear(first); err != nil {
		t.Error(err)
	}
	if text, _, _ := look(t); text != "second" || newBoard().Has(first) || !newBoard().Has(second) {
		t.Errorf("the clipboard holds %q, or says so: %t, %t", text, newBoard().Has(first), newBoard().Has(second))
	}
	if err := newBoard().Clear(second); err != nil {
		t.Error(err)
	}
}

// hold keeps the clipboard from others, as another app could, until release
// is called. It does not keep it for a time: how long the app tries before it
// gives up depends on the computer.
func hold(t *testing.T) (release func()) {
	t.Helper()
	opened, let, done := make(chan error, 1), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		err := withClipboard(func(uintptr) error {
			opened <- nil
			<-let
			return nil
		}, func(uintptr) {})
		if err != nil {
			opened <- fmt.Errorf("cannot hold the clipboard: %w", err)
		}
	}()
	if err := <-opened; err != nil {
		t.Fatal(err)
	}
	return func() {
		close(let)
		<-done
	}
}

func TestClipboardInUse(t *testing.T) {
	needClipboard(t)
	time.AfterFunc(300*time.Millisecond, hold(t))
	mark, err := newBoard().Put("s3cret")
	if err != nil {
		t.Errorf("did not wait for another app to finish: %v", err)
	}
	release := hold(t)
	if err := newBoard().Clear(mark); err == nil {
		t.Error("says the clipboard was cleared while another app had it")
	}
	if _, err := newBoard().Put("another"); err == nil {
		t.Error("says it copied while another app had the clipboard")
	}
	release()
	if text, _, _ := look(t); text != "s3cret" {
		t.Errorf("the clipboard holds %q", text)
	}
	if err := newBoard().Clear(mark); err != nil {
		t.Error(err)
	}
	if text, _, _ := look(t); text != "" {
		t.Errorf("the clipboard still holds %q", text)
	}
}
