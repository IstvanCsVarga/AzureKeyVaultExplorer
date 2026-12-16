//go:build demo && !server

package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/IstvanCsVarga/strongroom/internal/pressing"
)

var (
	//go:embed testdata/hostile.js
	hostile []byte
	//go:embed testdata/user.js
	user []byte
	//go:embed testdata/theme.js
	theme []byte
)

// Started with these variables, the test is the app: with a hostile page that
// tries to reach the target, with its own page and somebody who uses it, or
// with one that says how the system looks.
const (
	testPage   = "STRONGROOM_TEST_PAGE"
	testTarget = "STRONGROOM_TEST_TARGET"
)

func TestMain(m *testing.M) {
	target := os.Getenv(testTarget)
	var page fstest.MapFS
	switch os.Getenv(testPage) {
	case "hostile":
		page = fstest.MapFS{
			"index.html": {Data: []byte(`<!doctype html><meta name="target" content="` + target + `"><body><script type="module" src="/hostile.js"></script>`)},
			"hostile.js": {Data: hostile},
		}
	case "own":
		page = ownPage()
	case "theme":
		page = fstest.MapFS{
			"index.html": {Data: []byte(`<!doctype html><body><script type="module" src="/theme.js"></script>`)},
			"theme.js":   {Data: theme},
		}
	default:
		os.Exit(m.Run())
	}
	if err := show(page, target); err != nil {
		fmt.Println("failed:", err)
		os.Exit(1)
	}
}

// ownPage is the app's page with testdata/user.js in it.
func ownPage() fstest.MapFS {
	page := fstest.MapFS{"user.js": {Data: user}}
	_ = fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := files.ReadFile(name)
			page[strings.TrimPrefix(name, "frontend/dist/")] = &fstest.MapFile{Data: b}
		}
		return err
	})
	index := page["index.html"]
	index.Data = bytes.Replace(index.Data, []byte("<head>"), []byte(`<head><script type="module" src="/user.js"></script>`), 1)
	return page
}

func show(page fstest.MapFS, target string) error {
	o, err := backend()
	if err != nil {
		return err
	}
	go func() { // the test wants the app to quit
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		application.Get().Quit()
	}()
	return run(o, reports{page}, testBoard(target))
}

// reports prints what the page has to say. It says it by asking for files. The
// same way it has a key or a button of the app's dialogs pressed, and waits for
// that, or asks what the rest of the system gets to see.
type reports struct{ fstest.MapFS }

func (r reports) Open(name string) (fs.File, error) {
	if text, ok := strings.CutPrefix(name, "report/"); ok && path.Ext(text) != ".html" {
		if button, ok := strings.CutPrefix(text, "press "); ok {
			text = "asked before " + button + ": " + press(button)
		}
		if text == "offers" {
			text += ": " + pressing.Offers()
		}
		if key, ok := strings.CutPrefix(text, "key "); ok {
			if err := pressing.Key(key); err != nil {
				text += ": " + err.Error()
			}
		}
		fmt.Println(strings.ReplaceAll(text, "\n", " "))
	}
	return r.MapFS.Open(name)
}

// press returns what the dialog has said.
func press(button string) string {
	var text string
	var err error
	switch button {
	case "Return":
		err = pressing.Return()
	default:
		text, err = pressing.Button(button)
	}
	if err != nil {
		return err.Error()
	}
	return text
}

// listen notes everything that arrives at an address of this computer.
func listen(t *testing.T) (address string, heard func() []string) {
	t.Helper()
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp4", tcp.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tcp.Close(); udp.Close() })
	var mu sync.Mutex
	var all []string
	note := func(how string, b []byte) {
		mu.Lock()
		defer mu.Unlock()
		first, _, _ := strings.Cut(string(b), "\r\n")
		all = append(all, fmt.Sprintf("%s %q", how, first))
	}
	go func() {
		for {
			c, err := tcp.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				note("TCP connection", nil)
				_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
				b := make([]byte, 1024)
				n, _ := c.Read(b)
				note("TCP", b[:n])
				_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
			}()
		}
	}()
	go func() {
		for {
			b := make([]byte, 1024)
			n, _, err := udp.ReadFrom(b)
			if err != nil {
				return
			}
			note("UDP", b[:n])
		}
	}()
	return tcp.Addr().String(), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), all...)
	}
}

// watch starts the app with a page and returns what the page has said, by name,
// once it is done. The app then runs until quit.
func watch(t *testing.T, page, target string, each func(name string)) (said map[string]string, quit func() (logs string)) {
	t.Helper()
	app := exec.Command(os.Args[0])
	app.Env = append(os.Environ(), testPage+"="+page, testTarget+"="+target)
	var logs strings.Builder
	app.Stderr = &logs
	in, err := app.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := app.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	timeout := time.AfterFunc(2*time.Minute, func() { _ = app.Process.Kill() })
	t.Cleanup(func() { timeout.Stop() })

	said = map[string]string{}
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		name, text, _ := strings.Cut(lines.Text(), ": ")
		t.Log(lines.Text())
		said[name] = text
		each(name)
		if name == "done" {
			break
		}
	}
	if _, ok := said["done"]; !ok {
		t.Error("the page did not survive, so it left the app or crashed")
	}
	return said, func() string {
		fmt.Fprintln(in, "quit")
		if err := app.Wait(); err != nil {
			t.Errorf("the app ended with %v", err)
		}
		t.Logf("the app's log:\n%s", logs.String())
		return logs.String()
	}
}

// The built page has to work in each system's own web view. No token may reach
// it, and a secret only when the user asks to see it, not for copying.
func TestTheAppInItsWindow(t *testing.T) {
	needClipboard(t)
	target := fmt.Sprintf("own-%d", os.Getpid())
	said, quit := watch(t, "own", target, func(name string) {
		if text := selectedText(); name == "selected" && strings.Contains(text, "demo-") {
			t.Errorf("another app can paste what is selected: %q", text)
		}
	})
	defer quit()
	want := map[string]string{
		"broken": "", "row": "32", "shown": "demo-", "selected": "true", "still selected": "true", "offers": "", "the browser copies it": "false", "hidden": "true", "fits": "true",
		"answers with the value": "1", "answers with a token": "0",
		"without a theme": "normal rgba(0, 0, 0, 0)", "dark": "dark, dark system: true", "light": "light, dark system: false",
		"typed": "a", "tab goes round": "true", "left open": "0",
	}
	if runtime.GOOS == "windows" { // there the web view always follows the system
		delete(want, "dark")
		delete(want, "light")
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" { // nothing can press keys there
		delete(want, "typed")
		delete(want, "tab goes round")
		delete(want, "left open")
	}
	for name, want := range want {
		if said[name] != want {
			t.Errorf("%s: %q, want %q", name, said[name], want)
		}
	}
	if text := clipboardText(t, target); !strings.HasPrefix(text, "demo-") {
		t.Errorf("another app would paste %q, want the copied secret", text)
	}
}

// A script that gets into the page must not be able to send anything anywhere.
// And whatever happens, a copied secret has to be gone once the app has quit,
// and no secret may end up in the log.
func TestNothingLeavesTheWindow(t *testing.T) {
	needClipboard(t)
	address, heard := listen(t)
	known := 0
	said, quit := watch(t, "hostile", address, func(name string) {
		if got := heard(); len(got) > known {
			t.Errorf("got out of the window by %s:\n%s", name, strings.Join(got[known:], "\n"))
			known = len(got)
		}
	})
	for _, call := range []string{"openURL", "readClipboard", "writeClipboard", "event", "dialog"} {
		if !strings.Contains(said[call], "status 403") {
			t.Errorf("%s: got %q, want a refusal", call, said[call])
		}
	}
	for _, code := range []string{"markup", "evaluate"} {
		if said[code] == "ran" {
			t.Errorf("the page turned text into %s", code)
		}
	}
	if said["reveal"] != "got the secret" {
		t.Errorf("revealing a secret said %q", said["reveal"])
	}
	if !strings.Contains(said["another question"], "question") {
		t.Errorf("asking for two changes at once said %q, want a refusal", said["another question"])
	}
	if said["changed"] != "null" {
		t.Errorf("a change that nobody has agreed to said %q, want nothing", said["changed"])
	}
	if !strings.HasPrefix(said["asked before Create"], "Create new-one?") || !strings.Contains(said["refused"], `"no-role"`) {
		t.Errorf("a change that the user has agreed to: asked %q, then said %q, want to hear what Azure says", said["asked before Create"], said["refused"])
	}
	if !strings.Contains(said["other vault"], "you have not opened") {
		t.Errorf("a vault that is not the user's said %q, want a refusal", said["other vault"])
	}
	if said["copy"] != "30" {
		t.Errorf("copying a secret said %q, want to hear that it stays for 30 seconds", said["copy"])
	}
	secret := clipboardText(t, address)
	if !strings.HasPrefix(secret, "demo-") {
		t.Errorf("another app would paste %q, want the copied secret", secret)
	}
	logs := quit()
	if text := clipboardText(t, address); text != "" {
		t.Errorf("the clipboard still holds %q after the app has quit", text)
	}
	for _, secret := range []string{secret, "demo-typed-by-the-user"} {
		if secret != "" && strings.Contains(logs, secret) {
			t.Errorf("the secret %s is in the app's log", secret)
		}
	}
	if strings.Contains(logs, "no content rules") {
		t.Error("the second line of defence is missing")
	}
}
