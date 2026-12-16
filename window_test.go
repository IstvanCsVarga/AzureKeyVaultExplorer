//go:build demo && !server

package main

import (
	"bufio"
	_ "embed"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed testdata/hostile.js
var hostile []byte

// Started with this variable, the test is the app, with a hostile page.
const hostileTarget = "STRONGROOM_TEST_TARGET"

func TestMain(m *testing.M) {
	if target := os.Getenv(hostileTarget); target != "" {
		if err := showHostile(target); err != nil {
			fmt.Println("failed:", err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func showHostile(target string) error {
	o, err := backend()
	if err != nil {
		return err
	}
	go func() { // the test wants the app to quit
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		application.Get().Quit()
	}()
	page := reports{fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><meta name="target" content="` + target + `"><body><script type="module" src="/hostile.js"></script>`)},
		"hostile.js": {Data: hostile},
	}}
	return run(o, page, testBoard(target))
}

// reports prints what the page has to say. It says it by asking for files.
type reports struct{ fstest.MapFS }

func (r reports) Open(name string) (fs.File, error) {
	if dir, text := path.Split(name); dir == "report/" && path.Ext(text) != ".html" {
		fmt.Println(strings.ReplaceAll(text, "\n", " "))
	}
	return r.MapFS.Open(name)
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

// A script that gets into the page must not be able to send anything anywhere.
// And whatever happens, a copied secret has to be gone once the app has quit,
// and no secret may end up in the log.
func TestNothingLeavesTheWindow(t *testing.T) {
	needClipboard(t)
	address, heard := listen(t)
	app := exec.Command(os.Args[0])
	app.Env = append(os.Environ(), hostileTarget+"="+address)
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
	defer timeout.Stop()

	said := map[string]string{}
	known := 0
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		name, text, _ := strings.Cut(lines.Text(), ": ")
		t.Log(lines.Text())
		said[name] = text
		if got := heard(); len(got) > known {
			t.Errorf("got out of the window by %s:\n%s", name, strings.Join(got[known:], "\n"))
			known = len(got)
		}
		if name == "done" {
			break
		}
	}
	if _, ok := said["done"]; !ok {
		t.Error("the page did not survive, so it left the app or crashed")
	}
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
	if said["copy"] != "30" {
		t.Errorf("copying a secret said %q, want to hear that it stays for 30 seconds", said["copy"])
	}
	secret := clipboardText(t, address)
	if !strings.HasPrefix(secret, "demo-") {
		t.Errorf("another app would paste %q, want the copied secret", secret)
	}
	fmt.Fprintln(in, "quit")
	if err := app.Wait(); err != nil {
		t.Errorf("the app ended with %v", err)
	}
	if text := clipboardText(t, address); text != "" {
		t.Errorf("the clipboard still holds %q after the app has quit", text)
	}
	t.Logf("the app's log:\n%s", logs.String())
	if secret != "" && strings.Contains(logs.String(), secret) {
		t.Error("the secret is in the app's log")
	}
	if strings.Contains(logs.String(), "no content rules") {
		t.Error("the second line of defence is missing")
	}
}
