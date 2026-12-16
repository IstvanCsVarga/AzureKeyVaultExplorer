package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDefaultsWhenNoFile(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	got := s.Get()
	if got.Theme != "system" || got.ClipboardSeconds != 30 || len(got.Pins) != 0 {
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

func TestPinsIgnoreCaseAndDuplicates(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "settings.json"))
	id := "/subscriptions/S/resourceGroups/rg/providers/Microsoft.KeyVault/vaults/kv"
	for range 2 {
		if err := s.SetPinned(id, true); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(s.Get().Pins); n != 1 {
		t.Fatalf("got %d pins, want 1", n)
	}
	// Azure returns the same resource ID with different casing between APIs.
	if err := s.SetPinned("/SUBSCRIPTIONS/s/resourcegroups/RG/providers/microsoft.keyvault/vaults/KV", false); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Get().Pins); n != 0 {
		t.Errorf("got %d pins after unpin, want 0", n)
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

func TestCorruptFileIsKeptAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Get().Theme != "system" {
		t.Error("expected defaults")
	}
	if b, err := os.ReadFile(path + ".bad"); err != nil || string(b) != "{nope" {
		t.Errorf("corrupt file not preserved: %q %v", b, err)
	}
}
