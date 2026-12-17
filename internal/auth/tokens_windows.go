package auth

import "golang.org/x/sys/windows"

func tokenDir() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
}

// deleteSecret has nothing to do: the tokens are in an encrypted file.
func deleteSecret(string) error { return nil }

func isForeign(string) bool { return false }
