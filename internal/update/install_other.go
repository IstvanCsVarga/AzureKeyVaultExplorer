//go:build !darwin && !windows

package update

import (
	"context"
	"errors"
)

// Packages belong to the system here, and only an administrator can change them.

func placeOf(string) string { return "" }

func folderFor(string) string { return "" }

func unpack(context.Context, string, string) error { return errors.ErrUnsupported }

func shuttingDown() bool { return false }

func (u *Updater) replace(bool) error { return errors.ErrUnsupported }
