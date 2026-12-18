package update

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// CurrentPackage asks Windows for the package of this program.
func CurrentPackage() Package {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	name := make([]uint16, 128) // the longest that Windows allows
	length := uint32(len(name))
	if code, _, _ := kernel.NewProc("GetCurrentPackageFullName").Call(uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&name[0]))); code != 0 {
		return Package{}
	}
	var in Package
	windows.NewLazySystemDLL("kernelbase.dll").NewProc("GetStagedPackageOrigin").Call(uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&in.Origin)))
	folder := make([]uint16, windows.MAX_PATH)
	length = uint32(len(folder))
	if code, _, _ := kernel.NewProc("GetCurrentPackagePath").Call(uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&folder[0]))); code == 0 {
		in.Folder = windows.UTF16ToString(folder)
	}
	return in
}
