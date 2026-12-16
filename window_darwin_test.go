//go:build demo && !server

package main

import "testing"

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

// selectedText is empty because selecting is not copying here.
func selectedText() string { return "" }
