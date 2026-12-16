//go:build server

package main

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// board leaves the clipboard alone. Wails' server mode is only for trying out
// the page in a browser.
type board struct{ changes *atomic.Int64 }

func newBoard() board { return board{new(atomic.Int64)} }

func (b board) Put(string) (int64, error) { return b.changes.Add(1), nil }

func (b board) Clear(mark int64) error {
	b.changes.CompareAndSwap(mark, mark+1)
	return nil
}

func (b board) Has(mark int64) bool { return b.changes.Load() == mark }

func refuseNavigation() error { return nil }

func setTheme(*application.WebviewWindow, string, bool) {}
