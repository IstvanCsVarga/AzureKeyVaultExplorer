package update

import (
	"path/filepath"
	"testing"
)

func TestFromStore(t *testing.T) {
	apps := t.TempDir()
	folder := filepath.Join(apps, "Strongroom_2.2.0.0_x64__0123456789abc")
	program := filepath.Join(folder, "strongroom.exe")
	for name, c := range map[string]struct {
		in      Package
		program string
		want    bool
	}{
		"installed by the Store":                {Package{fromTheStore, folder}, program, true},
		"in a folder below":                     {Package{fromTheStore, folder}, filepath.Join(folder, "bin", "strongroom.exe"), true},
		"signed by somebody else":               {Package{5, folder}, program, false},
		"made by a company for its own PCs":     {Package{6, folder}, program, false},
		"of unknown origin":                     {Package{0, folder}, program, false},
		"started by a program from the Store":   {Package{fromTheStore, folder}, filepath.Join(apps, "Programs", "strongroom.exe"), false},
		"next to a folder that starts the same": {Package{fromTheStore, folder}, filepath.Join(folder+"2", "strongroom.exe"), false},
		"the folder itself":                     {Package{fromTheStore, folder}, folder, false},
		"without a folder":                      {Package{fromTheStore, ""}, program, false},
	} {
		if got := fromStore(c.in, c.program); got != c.want {
			t.Errorf("%s: got %t", name, got)
		}
	}
}
