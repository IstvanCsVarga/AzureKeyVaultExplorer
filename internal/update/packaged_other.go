//go:build !windows

package update

// Packaged reports whether this copy is from the Microsoft Store.
func Packaged() bool { return false }
