//go:build linux

// Package linux is the clipboard of a Linux desktop.
//
// GTK has one too, but not for secrets: it never hands out the content of KDE's
// mark, and on Wayland it can only clear the clipboard while its window has the
// focus. So Strongroom owns the clipboard itself, through a connection of its
// own for each copy, which ends when something else is copied.
package linux

import (
	"errors"
	"strings"
)

// Clipboard managers skip a text that carries this mark. KDE came up with it.
const mark, skip = "x-kde-passwordManagerHint", "secret"

// kinds are the names a text goes by. Apps ask for one or the other.
var kinds = []string{"text/plain;charset=utf-8", "text/plain", "UTF8_STRING", "STRING", "TEXT"}

// Board is the clipboard. Only one goroutine may use it at a time.
type Board struct {
	changes int64 // made by us
	last    held
}

// held is a copy on the clipboard.
type held struct {
	withdraw func()          // takes it back, unless something was copied since
	gone     <-chan struct{} // closed once something was, or the desktop is gone
}

func (b *Board) Put(secret string) (int64, error) {
	if strings.ContainsRune(secret, 0) {
		return 0, errors.New("the secret contains a zero character, which other apps could not paste")
	}
	last, err := viaWayland(secret)
	if err != nil {
		last, err = viaX11(secret)
	}
	if err != nil {
		return 0, err
	}
	b.changes++
	b.last = last
	return b.changes, nil
}

func (b *Board) Clear(mark int64) error {
	if mark == b.changes {
		b.last.withdraw()
		b.changes++
	}
	return nil
}

func (b *Board) Has(mark int64) bool {
	if mark != b.changes {
		return false
	}
	select {
	case <-b.last.gone:
		return false
	default:
		return true
	}
}
