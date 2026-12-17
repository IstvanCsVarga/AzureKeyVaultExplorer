//go:build linux

package linux

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Started with this variable, the test is an app that copies a secret and quits.
const quitter = "STRONGROOM_TEST_QUITTER"

func TestMain(m *testing.M) {
	how := os.Getenv(quitter)
	if how == "" {
		os.Exit(m.Run())
	}
	var b Board
	mark, err := b.Put("from an app that quit")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	time.Sleep(500 * time.Millisecond) // a clipboard manager takes its copy
	if how == "clears" {
		_ = b.Clear(mark)
	}
}

// needClipboard skips a test that would destroy what somebody has copied. A
// desktop has only one clipboard.
func needClipboard(t *testing.T) {
	t.Helper()
	if os.Getenv("CI") == "" || os.Getenv("DISPLAY")+os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("set CI=1 in a desktop whose clipboard nobody needs")
	}
}

// paste reads the clipboard the way another app would, as text or as one
// particular kind. There may be nothing to read.
func paste(kind string) string {
	name, args := "xclip", []string{"-selection", "clipboard", "-out"}
	if os.Getenv("SWAYSOCK") != "" {
		name, args = "wl-paste", []string{"--no-newline"}
	}
	if kind != "" {
		args = append(args, map[string]string{"xclip": "-target", "wl-paste": "--type"}[name], kind)
	}
	c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reader := exec.CommandContext(c, name, args...)
	reader.WaitDelay = time.Second
	out, _ := reader.Output()
	return string(out)
}

// soon waits for another app to see a text on the clipboard.
func soon(t *testing.T, want, why string) {
	t.Helper()
	got := paste("")
	for try := 0; got != want && try < 30; try++ {
		time.Sleep(100 * time.Millisecond)
		got = paste("")
	}
	if got != want {
		t.Errorf("another app would paste %.40q, want %.40q: %s", got, want, why)
	}
}

// copyElsewhere copies as another app would, and leaves it on the clipboard.
func copyElsewhere(t *testing.T, text string) {
	t.Helper()
	copier := exec.Command("xclip", "-selection", "clipboard", "-in")
	if os.Getenv("SWAYSOCK") != "" {
		copier = exec.Command("wl-copy")
	}
	copier.Stdin = strings.NewReader(text)
	if err := copier.Run(); err != nil {
		t.Fatal(err)
	}
	soon(t, text, "it has just been copied")
}

func TestSecretsAreMarkedOnTheClipboard(t *testing.T) {
	needClipboard(t)
	var b Board
	// The longest is 25 KB, as long as a secret in a vault may be.
	for _, secret := range []string{"hunter2", "pässwörd 🔑\nline two", strings.Repeat("s3cret ", 3600)} {
		mark, err := b.Put(secret)
		if err != nil {
			t.Fatalf("%d characters: %v", len(secret), err)
		}
		for _, kind := range append(kinds, "") {
			if got := paste(kind); got != secret {
				t.Errorf("as %q another app would paste %d characters, want %d", kind, len(got), len(secret))
			}
		}
		if got := paste("x-kde-passwordManagerHint"); got != "secret" {
			t.Errorf("the mark for clipboard managers says %.20q", got)
		}
		if !b.Has(mark) {
			t.Error("says that the secret is gone")
		}
		if err := b.Clear(mark); err != nil {
			t.Error(err)
		}
		if b.Has(mark) {
			t.Error("says that the secret is still there")
		}
		soon(t, "", "the secret was cleared")
	}
	if _, err := b.Put("with\x00zero"); err == nil {
		t.Error("cut a secret short")
	}
}

func TestClearLeavesLaterCopiesAlone(t *testing.T) {
	needClipboard(t)
	var b Board
	first, err := b.Put("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.Put("second")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Clear(first); err != nil {
		t.Error(err)
	}
	time.Sleep(200 * time.Millisecond)
	soon(t, "second", "only the copy before it was cleared")
	if b.Has(first) || !b.Has(second) {
		t.Errorf("says that the first is there: %t, the second: %t", b.Has(first), b.Has(second))
	}
	copyElsewhere(t, "somebody else")
	time.Sleep(200 * time.Millisecond)
	if b.Has(second) {
		t.Error("says that the second is still there")
	}
	if err := b.Clear(second); err != nil {
		t.Error(err)
	}
	time.Sleep(200 * time.Millisecond)
	soon(t, "somebody else", "only Strongroom's copy was cleared")
}

// The connection of a copy has to end with the next one. An X server takes 256.
func TestConnectionsEnd(t *testing.T) {
	needClipboard(t)
	open := func() int {
		all, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatal(err)
		}
		return len(all)
	}
	var b Board
	if _, err := b.Put("copy"); err != nil {
		t.Fatal(err)
	}
	before := open()
	for i := range 300 {
		if _, err := b.Put("copy"); err != nil {
			t.Fatalf("copy %d: %v", i, err)
		}
	}
	for try := 0; open() > before && try < 30; try++ {
		time.Sleep(100 * time.Millisecond)
	}
	if now := open(); now > before {
		t.Errorf("%d files are open, and after one copy there were %d", now, before)
	}
}

// Somebody else may copy just when Strongroom clears and has not heard of it.
func TestClearingAtTheLastMoment(t *testing.T) {
	needClipboard(t)
	if os.Getenv("SWAYSOCK") != "" {
		t.Skip("on Wayland there is no such moment")
	}
	s := connect()
	if !s.take("ours") {
		t.Fatal("could not take the clipboard")
	}
	time.Sleep(10 * time.Millisecond)
	copyElsewhere(t, "theirs")
	s.giveUp()
	time.Sleep(200 * time.Millisecond)
	soon(t, "theirs", "only Strongroom's copy was cleared")
}

// Some desktops keep the last text and bring it back once its app is gone. Run
// this in GNOME, which does, or it proves nothing.
func TestASecretStaysAwayAfterQuitting(t *testing.T) {
	needClipboard(t)
	for _, how := range []string{"leaves", "clears"} {
		app := exec.Command(os.Args[0])
		app.Env = append(os.Environ(), quitter+"="+how)
		if out, err := app.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		time.Sleep(time.Second)
		switch got := paste(""); {
		case how == "leaves":
			t.Logf("this desktop brings a text back: %t", got != "")
		case got != "":
			t.Errorf("%q is back after it was cleared and the app has quit", got)
		}
	}
}

// An app may ask for a secret and never read it. Others must not wait for it.
func TestAnAppThatNeverReads(t *testing.T) {
	needClipboard(t)
	if os.Getenv("SWAYSOCK") == "" {
		t.Skip("only Wayland hands over the text through a pipe")
	}
	var b Board
	long := strings.Repeat("more than a pipe holds", 10000)
	if _, err := b.Put(long); err != nil {
		t.Fatal(err)
	}
	reader := exec.Command("wl-paste")
	if _, err := reader.StdoutPipe(); err != nil { // nobody reads this
		t.Fatal(err)
	}
	if err := reader.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Process.Kill(); _ = reader.Wait() }()
	time.Sleep(200 * time.Millisecond)
	if got := paste(""); got != long {
		t.Errorf("another app would paste %d characters, want %d", len(got), len(long))
	}
}

// On GNOME only Xwayland would be gone, and Strongroom has to live on.
func TestTheXServerGoesAway(t *testing.T) {
	if _, err := exec.LookPath("xclip"); err != nil {
		t.Skip(err)
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("SWAYSOCK", "")
	t.Setenv("DISPLAY", ":98")
	t.Setenv("XAUTHORITY", "/dev/null")
	server := exec.Command("Xvfb", ":98", "-nolisten", "tcp")
	if err := server.Start(); err != nil {
		t.Skip(err)
	}
	var b Board
	mark, err := b.Put("hunter2")
	for try := 0; err != nil && try < 50; try++ {
		time.Sleep(100 * time.Millisecond)
		mark, err = b.Put("hunter2")
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := paste(""); got != "hunter2" {
		t.Errorf("another app would paste %q", got)
	}
	_ = server.Process.Kill()
	_ = server.Wait()
	time.Sleep(200 * time.Millisecond)
	if b.Has(mark) {
		t.Error("says that the secret is still there")
	}
	if err := b.Clear(mark); err != nil {
		t.Error(err)
	}
	if _, err := b.Put("another"); err == nil {
		t.Error("copied to a server that is gone")
	}
}
