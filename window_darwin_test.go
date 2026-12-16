//go:build demo && !server

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// testBoard leaves the clipboard of whoever runs the tests alone.
func testBoard(address string) board { return board{name: "strongroom-test-" + address} }

func needClipboard(*testing.T) {}

func clipboardText(t *testing.T, address string) string {
	got := look(t, testBoard(address).name)
	if got.Text == nil {
		return ""
	}
	return *got.Text
}

// webFolders is where the web view keeps its files, under the program's name.
func webFolders() []string {
	home, _ := os.UserHomeDir()
	name := filepath.Base(os.Args[0])
	return []string{filepath.Join(home, "Library/WebKit", name), filepath.Join(home, "Library/Caches", name)}
}

// selectedText is empty because selecting is not copying here.
func selectedText() string { return "" }
