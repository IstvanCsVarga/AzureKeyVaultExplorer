package auth

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

var installDirs = []string{
	filepath.Join(os.Getenv("ProgramFiles"), `Microsoft SDKs\Azure\CLI2\wbin`),
	filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft SDKs\Azure\CLI2\wbin`),
}

// command runs without the console window Windows would otherwise open.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = os.Getenv("SystemRoot") // Python adds the current folder to its module path
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	// az is a batch file that starts Python, which would outlive it.
	cmd.Cancel = func() error {
		kill := exec.Command(filepath.Join(os.Getenv("SystemRoot"), `System32\taskkill.exe`), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = cmd.SysProcAttr
		return kill.Run()
	}
	cmd.WaitDelay = time.Second
	return cmd
}
