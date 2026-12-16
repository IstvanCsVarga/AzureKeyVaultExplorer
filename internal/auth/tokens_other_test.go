//go:build !darwin

package auth

import (
	"os"
	"path/filepath"
	"testing"
)

func damageTokens(t *testing.T, name string) {
	t.Helper()
	dir, err := tokenDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(dir, ".IdentityService", name), 100); err != nil {
		t.Fatal(err)
	}
}
