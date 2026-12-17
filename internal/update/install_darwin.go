package update

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// placeOf returns the app that a program is in, if the user can replace it.
func placeOf(program string) string {
	app := filepath.Dir(filepath.Dir(filepath.Dir(program)))
	// macOS starts an app that was only downloaded from a copy of its own.
	if filepath.Ext(app) != ".app" || strings.Contains(app, "/AppTranslocation/") {
		return ""
	}
	if unix.Access(app, unix.W_OK) != nil || unix.Access(filepath.Dir(app), unix.W_OK) != nil {
		return ""
	}
	return app
}

// folderFor is on the same disk, because only there two apps can change places.
func folderFor(app string) string { return filepath.Dir(app) }

func fresh(work string) string { return filepath.Join(work, "Strongroom.app") }

// unpack takes the app out of a disk image.
func unpack(ctx context.Context, work, image string) error {
	volume := filepath.Join(work, "image")
	if err := os.Mkdir(volume, 0o700); err != nil {
		return err
	}
	// Ending this halfway could leave the image open for ever.
	hdiutil := func(args ...string) error {
		whole, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		_, err := run(whole, "/usr/bin/hdiutil", args...)
		return err
	}
	app := fresh(work)
	err := hdiutil("attach", "-quiet", "-readonly", "-nobrowse", "-noautoopen", "-mountpoint", volume, image)
	if err == nil {
		_, err = run(ctx, "/usr/bin/ditto", filepath.Join(volume, "Strongroom.app"), app)
	}
	if open := hdiutil("detach", "-quiet", "-force", volume); err == nil {
		err = open
	}
	if err != nil {
		return err
	}
	if _, err := run(ctx, "/usr/bin/codesign", "--verify", "--strict", app); err != nil {
		return err
	}
	wanted, err := run(ctx, "/usr/bin/plutil", "-extract", "LSMinimumSystemVersion", "raw", filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		return err
	}
	if system, err := unix.Sysctl("kern.osproductversion"); err != nil || later(wanted, system) {
		return errors.Join(fmt.Errorf("the new version needs macOS %s", wanted), err)
	}
	return nil
}

// later compares versions such as 13.0 and 26.1.2.
func later(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(as), len(bs)) {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// run returns what a tool of macOS prints.
func run(ctx context.Context, tool string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, tool, args...).Output()
	var failed *exec.ExitError
	if errors.As(err, &failed) {
		line, _, _ := strings.Cut(strings.TrimSpace(string(failed.Stderr)), "\n")
		err = fmt.Errorf("%s: %s", filepath.Base(tool), cmp.Or(line, failed.Error()))
	}
	return strings.TrimSpace(string(out)), err
}

// shuttingDown does not matter here, because it only takes a moment.
func shuttingDown() bool { return false }

// replace has the old and the new app change places in one step, so there is
// always one that works. It waits for the app to quit, because the Keychain
// compares an app that runs with its files.
func (u *Updater) replace(again bool) error {
	err := unix.RenamexNp(fresh(u.work), u.place, unix.RENAME_SWAP)
	u.clear()
	if again {
		wait := exec.Command("/bin/sh", "-c", `while /bin/kill -0 "$0" 2>/dev/null; do /bin/sleep 0.1; done; exec /usr/bin/open -n "$1"`, strconv.Itoa(os.Getpid()), u.place)
		wait.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		err = errors.Join(err, wait.Start())
	}
	return err
}
