package update

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// placeOf returns the folder of a program, if our installer has put it there.
func placeOf(program string) string {
	entry, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\Strongroom`, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err != nil {
		return ""
	}
	defer entry.Close()
	folder, _, err := entry.GetStringValue("InstallLocation")
	if err != nil || !strings.EqualFold(filepath.Clean(folder), filepath.Dir(program)) {
		return ""
	}
	return filepath.Dir(program)
}

// folderFor is the one that the uninstaller removes.
func folderFor(string) string {
	folder, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(folder, "Strongroom")
}

// unpack has nothing to do, because the installer does it all.
func unpack(context.Context, string, string) error { return nil }

// shuttingDown reports whether Windows would end the installer halfway.
func shuttingDown() bool {
	const shuttingDown = 0x2000
	now, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics").Call(shuttingDown)
	return now != 0
}

// replace starts the installer, which waits until the app has quit.
func (u *Updater) replace(again bool) error {
	setup := filepath.Join(u.work, asset(u.ready))
	install := exec.Command(setup)
	install.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `"` + setup + `" /S /UPDATE`,
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	if again {
		install.SysProcAttr.CmdLine += " /RESTART"
	}
	return install.Start()
}
