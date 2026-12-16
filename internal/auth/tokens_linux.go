package auth

import (
	"context"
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
func deleteSecret(context.Context, string) error { return nil }
