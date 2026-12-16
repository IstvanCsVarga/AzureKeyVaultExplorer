package auth

import (
	"os"
	"path/filepath"
)

func tokenDir() (string, error) {
	if dir := os.Getenv("XDG_CACHE_HOME"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".cache"), err
}

// deleteSecret has nothing to do: the tokens are in an encrypted file.
func deleteSecret(string) error { return nil }

func isForeign(string) bool { return false }
