package store

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestDefaultsWhenNoFile(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	got := s.Get()
	if got.Theme != "system" || got.ClipboardSeconds != 30 || got.Updates != "tell" || len(got.Pins) != 0 {
		t.Errorf("unexpected defaults: %+v", got)
	}
}

func TestUpdatePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(v *Settings) { v.Theme = "dark"; v.TenantID = "t1" }); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Get(); got.Theme != "dark" || got.TenantID != "t1" || got.ClipboardSeconds != 30 {
		t.Errorf("not persisted: %+v", got)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v, want 0600", info.Mode().Perm())
		}
	}
}

// Whatever else is in the folder, only this user can read the settings, and
// nothing is left over.
func TestSavingLeavesOneFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path+".tmp", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ := Open(path)
	for _, theme := range []string{"dark", "light"} {
		if err := s.Update(func(v *Settings) { v.Theme = theme }); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(path + ".tmp"); err != nil {
		t.Errorf("took a file that was already there: %v", err)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("got %v, %v", info.Mode(), err)
	}

	// The last step of saving fails if there is a folder in the way.
	_ = os.Remove(path)
	if err := os.MkdirAll(filepath.Join(path, "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(v *Settings) { v.Theme = "dark" }); err == nil {
		t.Error("expected an error")
	}
	if s.Get().Theme != "light" {
		t.Error("kept a change that was not saved")
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("left behind %v", files)
	}
}

func TestPinsIgnoreCaseAndDuplicates(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "settings.json"))
	for _, name := range []string{"Payments", "payments"} {
		if err := s.SetPinned(name, true); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(s.Get().Pins); n != 1 {
		t.Fatalf("got %d pins, want 1", n)
	}
	if err := s.SetPinned("PAYMENTS", false); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Get().Pins); n != 0 {
		t.Errorf("got %d pins after unpin, want 0", n)
	}
}

// People edit this file by hand, and old versions may have written it.
func TestOddValuesBecomeDefaults(t *testing.T) {
	for _, content := range []string{
		`{"theme":"purple","clipboardSeconds":-5,"pins":null,"signIn":"carrier pigeon","updates":"sometimes"}`,
		`{"clipboardSeconds":99999999999}`, `{}`, `null`,
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Get(); got.Theme != "system" || got.ClipboardSeconds != 30 || got.Pins == nil || got.SignIn != "" || got.Updates != "tell" {
			t.Errorf("%s gave %+v", content, got)
		}
	}
}

func TestGetReturnsACopy(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "settings.json"))
	_ = s.SetPinned("a", true)
	s.Get().Pins[0] = "changed"
	if s.Get().Pins[0] != "a" {
		t.Error("caller changed the stored settings")
	}
}

// Whatever is wrong with the file, the app has to start, say what happened, and
// not destroy what may still be of use.
func TestUnreadableFileIsKeptAside(t *testing.T) {
	for name, make := range map[string]func(path string) error{
		"broken":    func(path string) error { return os.WriteFile(path, []byte("{nope"), 0o600) },
		"no access": func(path string) error { return os.WriteFile(path, []byte("{nope"), 0) },
		"a folder":  func(path string) error { return os.Mkdir(path, 0o700) },
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if err := make(path); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadFile(path); name == "no access" && err == nil {
				t.Skip("this user can read everything")
			}
			s, err := Open(path)
			if err == nil || !strings.Contains(err.Error(), path+".bad") {
				t.Errorf("got %v, want to hear where the file went", err)
			}
			if s.Get().Theme != "system" {
				t.Error("expected defaults")
			}
			if _, err := os.Stat(path + ".bad"); err != nil {
				t.Errorf("the file is gone: %v", err)
			}
			if err := s.Update(func(s *Settings) { s.Theme = "dark" }); err != nil {
				t.Errorf("cannot save: %v", err)
			}
			if again, err := Open(path); err != nil || again.Get().Theme != "dark" {
				t.Errorf("got %+v, %v after a restart", again.Get(), err)
			}
		})
	}
}

func TestEveryUnreadableFileIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, content := range []string{`{"pins":["payments"],`, "{", "{{"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Open(path)
		if err == nil {
			t.Fatalf("read %s", content)
		}
		kept, _ := filepath.Glob(path + "?*") // in alphabetical order
		last := kept[len(kept)-1]
		if b, _ := os.ReadFile(last); string(b) != content || !strings.Contains(err.Error(), last) {
			t.Errorf("%s holds %s, want %s; the user would read %v", last, b, content, err)
		}
	}
	if kept, _ := filepath.Glob(path + "?*"); len(kept) != 3 {
		t.Errorf("kept %v", kept)
	}
}

func TestColumns(t *testing.T) {
	for saved, want := range map[string][]string{
		`{}`:               {"expires", "updated"}, // also the file of an older Strongroom
		`{"columns":null}`: {"expires", "updated"},
		`{"columns":[]}`:   {},
		`{"columns":["tags","value","type","tags"]}`: {"tags", "type"},
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(path)
		if got := s.Get().Columns; err != nil || got == nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, %v, want %q", saved, got, err, want)
		}
	}
}
