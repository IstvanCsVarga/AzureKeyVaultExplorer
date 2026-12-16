package auth

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// deleteTokens removes what azidentity/cache stored under name. That package
// cannot delete, so this repeats where it keeps things. TestSignOut fails if an
// update changes that.
func deleteTokens(ctx context.Context, name string) error {
	dir, err := tokenDir()
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range []string{name, name + ".cae"} {
		errs = append(errs, deleteSecret(ctx, name))
		// On macOS this file is only a marker; elsewhere it holds the tokens.
		if err := os.Remove(filepath.Join(dir, ".IdentityService", name)); !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
