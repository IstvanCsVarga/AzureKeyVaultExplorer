//go:build demo && !server

package main

import "testing"

func testBoard(string) board { return board{} }

func clipboardText(t *testing.T, _ string) string {
	text, _, _ := look(t)
	return text
}

// selectedText is empty because selecting is not copying here.
func selectedText() string { return "" }
