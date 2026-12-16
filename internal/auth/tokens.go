package auth

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// deleteTokens removes what azidentity/cache stored under name. That package
// cannot delete, so this repeats where it keeps things. TestSignOut fails if an
// update changes that.
func deleteTokens(name string) error {
	dir, err := tokenDir()
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range []string{name, name + ".cae"} {
		errs = append(errs, deleteSecret(name))
		// On macOS this file is only a marker; elsewhere it holds the tokens.
		if err := os.Remove(filepath.Join(dir, ".IdentityService", name)); !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// areForeign says whether the system would ask the user for a password before
// this version of the app may read what another one has stored under name. macOS
// does: without a certificate from Apple, every version is another app to it.
func areForeign(name string) bool {
	return isForeign(name) || isForeign(name+".cae")
}
