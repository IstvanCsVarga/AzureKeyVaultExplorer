package update

import "testing"

// What Windows says in a package, TestPackage of build/windows asks there.
func TestNotInAPackage(t *testing.T) {
	if in := CurrentPackage(); in != (Package{}) || FromStore() {
		t.Errorf("a plain program is in the package %+v", in)
	}
}
