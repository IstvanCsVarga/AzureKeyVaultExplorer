//go:build !windows

package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

func script(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// isolate hides whatever az and shell the machine really has.
func isolate(t *testing.T) {
	t.Helper()
	old := installDirs
	installDirs = nil
	t.Cleanup(func() { installDirs = old })
	t.Setenv("SHELL", "")
	t.Setenv("PATH", "/usr/bin:/bin")
}

// fakeAz puts an az script on PATH and returns a function listing its calls.
func fakeAz(t *testing.T, body string) func() []string {
	t.Helper()
	isolate(t)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	script(t, filepath.Join(dir, "az"), `echo "$@" >> '`+log+"'\n"+body)
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return func() []string {
		b, _ := os.ReadFile(log)
		return strings.Split(strings.TrimSpace(string(b)), "\n")
	}
}

func TestFromCLI(t *testing.T) {
	token := jwt(t, map[string]any{"tid": string(contoso), "oid": "o1", "upn": "ana@contoso.com"})
	calls := fakeAz(t, "echo 'WARNING: something' >&2\ncat <<'J'\n"+tokenJSON(token, time.Hour)+"\nJ")
	s, err := FromCLI(t.Context(), contoso)
	if err != nil {
		t.Fatal(err)
	}
	if s.Account.Name != "ana@contoso.com" || s.Method != MethodCLI || s.Tenant != contoso {
		t.Errorf("got %+v", s)
	}
	// The next client to ask for the same token must not start az again.
	if _, err := s.Credential().GetToken(t.Context(), policy.TokenRequestOptions{Scopes: []string{armScope}}); err != nil {
		t.Fatal(err)
	}
	if got := calls(); len(got) != 1 {
		t.Errorf("az ran %d times, want 1: %q", len(got), got)
	}
}

func TestFromCLINotInstalled(t *testing.T) {
	isolate(t)
	if _, err := FromCLI(t.Context(), ""); !errors.Is(err, ErrNoCLI) {
		t.Errorf("got %v, want ErrNoCLI", err)
	}
}

// az fails the same way for everything, but names "az login" if that helps.
func TestFromCLIFails(t *testing.T) {
	for _, tt := range []struct {
		name, stderr string
		signIn       bool
	}{
		{"not signed in", "Please run 'az login' to setup account.", true},
		{"expired", "AADSTS70043: The refresh token has expired.\nRun the command below to authenticate interactively; additional arguments may be added as needed:\naz logout\naz login", true},
		{"offline", "HTTPSConnectionPool(host='login.microsoftonline.com', port=443): Max retries exceeded", false},
		{"broken", "/opt/homebrew/bin/az: line 2: python: No such file or directory", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := fakeAz(t, "cat >&2 <<'E'\nERROR: "+tt.stderr+"\nE\nexit 1")
			_, err := FromCLI(t.Context(), "")
			var need *SignInRequiredError
			if errors.As(err, &need) != tt.signIn {
				t.Errorf("got %T, want a sign-in: %v", err, tt.signIn)
			}
			if err == nil || strings.TrimPrefix(err.Error(), "sign-in required: ") != tt.stderr {
				t.Errorf("got %v, want az's own explanation %q", err, tt.stderr)
			}
			if n := len(calls()); n != 1 {
				t.Errorf("az ran %d times for one failure", n)
			}
		})
	}
}

func TestFromCLIHangs(t *testing.T) {
	old := cliTimeout
	cliTimeout = 300 * time.Millisecond
	t.Cleanup(func() { cliTimeout = old })
	pidFile := filepath.Join(t.TempDir(), "pid")
	fakeAz(t, "sleep 30 & echo $! > '"+pidFile+"'; wait")

	start := time.Now()
	_, err := FromCLI(t.Context(), "")
	var need *SignInRequiredError
	if err == nil || errors.As(err, &need) || !strings.Contains(err.Error(), "did not answer") {
		t.Errorf("got %v, want a timeout", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := FromCLI(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
	b, _ := os.ReadFile(pidFile)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	for range 50 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("a program az started is still running")
}

// An app opened from Finder or a launcher does not get the shell's PATH.
func TestFindCLIAsksTheLoginShell(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	az := script(t, filepath.Join(dir, "az"), "")
	// Startup files print all sorts of things around the value we want.
	t.Setenv("SHELL", script(t, filepath.Join(t.TempDir(), "shell"),
		`echo "Welcome back!"; PATH=".:`+dir+`:$PATH"; export PATH; for c; do :; done; eval "$c"; echo bye`))
	got, err := findCLI(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.az != az {
		t.Errorf("found %q, want %q", got.az, az)
	}
	if !strings.HasPrefix(got.path, "/usr/bin:/bin:") {
		t.Errorf("the original PATH must keep priority: %s", got.path)
	}
	if strings.Contains(got.path, ":.:") {
		t.Errorf("kept a relative folder, which would run az from the current one: %s", got.path)
	}
}

func TestFindCLIAvoidsTheShellWhenItCan(t *testing.T) {
	isolate(t)
	marker := filepath.Join(t.TempDir(), "ran")
	t.Setenv("SHELL", script(t, filepath.Join(t.TempDir(), "shell"), "touch '"+marker+"'"))
	dir := t.TempDir()
	az := script(t, filepath.Join(dir, "az"), "")
	installDirs = []string{dir}
	if got, err := findCLI(t.Context()); err != nil || got.az != az {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("started a login shell for nothing")
	}
}

func TestFindCLISurvivesABrokenShell(t *testing.T) {
	old := shellTimeout
	shellTimeout = 300 * time.Millisecond
	t.Cleanup(func() { shellTimeout = old })
	dir := t.TempDir()
	for name, shell := range map[string]string{
		"hangs":       script(t, filepath.Join(dir, "hangs"), "sleep 30"),
		"fails":       script(t, filepath.Join(dir, "fails"), "exit 3"),
		"missing":     "/nonexistent/shell",
		"relative":    "sh",
		"unset":       "",
		"no PATH out": script(t, filepath.Join(dir, "silent"), "echo hello"),
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			t.Setenv("SHELL", shell)
			start := time.Now()
			if _, err := findCLI(t.Context()); !errors.Is(err, ErrNoCLI) {
				t.Errorf("got %v, want ErrNoCLI", err)
			}
			if d := time.Since(start); d > 3*time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
}
