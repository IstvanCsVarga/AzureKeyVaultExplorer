package update

import (
	"os"
	"path/filepath"
)

// Package is what Windows says about the package that a program runs in.
// Outside a package it is empty.
type Package struct {
	Origin uint32 // who has installed it, as Windows numbers them
	Folder string // where its files are
}

// fromTheStore is the origin of what the Microsoft Store has installed.
const fromTheStore = 3

// FromStore reports whether the Microsoft Store has installed this program,
// and so brings its new versions.
func FromStore() bool {
	program, err := os.Executable()
	return err == nil && fromStore(CurrentPackage(), program)
}

// fromStore reports whether a program is a part of a package from the Store.
// Being in a package is not enough: companies make their own of other people's
// programs, and what a packaged program starts is in its package as well.
func fromStore(in Package, program string) bool {
	if in.Origin != fromTheStore {
		return false
	}
	below, err := filepath.Rel(in.Folder, program)
	return err == nil && below != "." && filepath.IsLocal(below)
}
