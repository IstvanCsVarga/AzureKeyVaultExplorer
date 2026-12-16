package auth

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const pidFile = "STRONGROOM_TEST_PID_FILE"

// TestHelper is the program that the az of the next test starts.
func TestHelper(t *testing.T) {
	file := os.Getenv(pidFile)
	if file == "" {
		t.Skip("only for the next test")
	}
	if err := os.WriteFile(file, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Minute)
}

// az is a batch file that starts Python. Giving up on az has to stop both.
func TestGivingUpStopsWhatAzStarted(t *testing.T) {
	old := cliTimeout
	cliTimeout = 5 * time.Second
	t.Cleanup(func() { cliTimeout = old })
	file := filepath.Join(t.TempDir(), "pid")
	t.Setenv(pidFile, file)
	az := filepath.Join(t.TempDir(), "az.cmd")
	if err := os.WriteFile(az, []byte("@\""+os.Args[0]+"\" -test.run=^TestHelper$\r\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := (cli{az, os.Getenv("PATH")}).run(t.Context()); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Errorf("got %v, want a timeout", err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("az did not start the program:", err)
	}
	pid, err := strconv.Atoi(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return // it is gone
	}
	defer windows.CloseHandle(h)
	if event, _ := windows.WaitForSingleObject(h, 2000); event != windows.WAIT_OBJECT_0 {
		t.Error("the program is still running")
		_ = windows.TerminateProcess(h, 1)
	}
}
