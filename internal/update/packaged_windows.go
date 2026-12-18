package update

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Packaged reports whether Windows has installed this copy as a package, like
// the one in the Microsoft Store. Such a copy cannot replace itself: the Store
// brings the next version.
func Packaged() bool {
	// Without room for the name, a program in a package is told how long the
	// name is, and any other that it has none.
	var length uint32
	code, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackageFullName").Call(uintptr(unsafe.Pointer(&length)), 0)
	return windows.Errno(code) == windows.ERROR_INSUFFICIENT_BUFFER
}
