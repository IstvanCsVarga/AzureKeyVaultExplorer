package auth

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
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
	cmd.WaitDelay = time.Second
	return cmd
}
