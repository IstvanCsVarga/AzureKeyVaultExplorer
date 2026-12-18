package update

import "testing"

// build/windows tries it inside a package.
func TestPackaged(t *testing.T) {
	if Packaged() {
		t.Error("a test is not a package")
	}
}
