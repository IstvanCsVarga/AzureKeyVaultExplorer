//go:build !windows

package update

// CurrentPackage is empty, because only Windows has such packages.
func CurrentPackage() Package { return Package{} }
