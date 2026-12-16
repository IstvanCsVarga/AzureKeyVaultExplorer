//go:build server

package main

import "sync/atomic"

// board leaves the clipboard alone. Wails' server mode is only for trying out
// the page in a browser.
type board struct{ copies *atomic.Int64 }

func newBoard() board { return board{new(atomic.Int64)} }

func (b board) Put(string) (int64, error) { return b.copies.Add(1), nil }

func (board) Clear(int64) error { return nil }

func refuseNavigation() error { return nil }
