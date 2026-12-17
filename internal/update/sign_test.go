package update

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// gh stands in for GitHub's tool. It has what is in the folder "draft", and
// what "built" lists as the checksums and commits that GitHub has built.
const gh = `#!/bin/sh
case "$1 $2" in
"release download") cp "$FAKE"/draft/* . ;;
"release upload") cp "$4" "$FAKE/uploaded" ;;
"attestation verify")
	sum=$(shasum -a 256 "$3" | cut -d' ' -f1)
	while [ $# -gt 0 ]; do [ "$1" = --source-digest ] && commit=$2; shift; done
	grep -qx "$sum $commit" "$FAKE/built" ;;
esac
`

// The owner's signature is what everybody trusts, so build/sign.sh must not give
// it to a list that somebody else has had a hand in.
func TestSign(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("releases are not signed there")
	}
	script, err := os.ReadFile("../../build/sign.sh")
	if err != nil {
		t.Fatal(err)
	}
	const dmg, setup = "Strongroom-2.1.0.dmg", "Strongroom-2.1.0-setup.exe"
	sum := func(content string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(content))) }
	for name, test := range map[string]struct {
		change func(files map[string]string)
		moved  bool // the tag, after the files were built
		ok     bool
	}{
		"as GitHub built it":  {func(map[string]string) {}, false, true},
		"a file was replaced": {func(f map[string]string) { f[dmg] = "a virus" }, false, false},
		"a file was replaced, and its checksum": {func(f map[string]string) {
			f["SHA256SUMS"] = strings.Replace(f["SHA256SUMS"], sum(f[dmg]), sum("a virus"), 1)
			f[dmg] = "a virus"
		}, false, false},
		"one more file": {func(f map[string]string) { f["notes.txt"] = "hello" }, false, false},
		"one more file in the list": {func(f map[string]string) {
			f["SHA256SUMS"] += sum("a virus") + "  Strongroom-2.1.0-setup.exe\n"
		}, false, false},
		// wc does not count that line, and the app would read it.
		"one more file in the list, without a line break": {func(f map[string]string) {
			f["SHA256SUMS"] += sum("a virus") + "  Strongroom-2.1.0-setup.exe"
		}, false, false},
		"a file is there twice": {func(f map[string]string) {
			f["SHA256SUMS"] += sum(f[dmg]) + "  " + dmg + ".x\n" + sum("a virus") + "  " + dmg + "\n"
			f[dmg+".x"] = f[dmg]
			f["Strongroom-2.1.0.y"] = f[dmg]
		}, false, false},
		"a file is missing": {func(f map[string]string) { delete(f, dmg) }, false, false},
		"another version": {func(f map[string]string) {
			f["Strongroom-2.0.0.dmg"] = f[dmg]
			f["SHA256SUMS"] += sum(f[dmg]) + "  Strongroom-2.0.0.dmg\n"
		}, false, false},
		"somebody has moved the tag": {func(map[string]string) {}, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			write := func(path, content string) {
				t.Helper()
				path = filepath.Join(folder, path)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			run := func(name string, args ...string) (string, error) {
				cmd := exec.Command(name, args...)
				cmd.Dir = folder
				cmd.Env = append(os.Environ(), "FAKE="+folder, "PATH="+filepath.Join(folder, "bin")+":"+os.Getenv("PATH"), "TMPDIR="+folder,
					"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
				out, err := cmd.CombinedOutput()
				return strings.TrimSpace(string(out)), err
			}
			must := func(name string, args ...string) string {
				t.Helper()
				out, err := run(name, args...)
				if err != nil {
					t.Fatalf("%s %v: %v\n%s", name, args, err, out)
				}
				return out
			}
			must("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", "key")
			public, err := os.ReadFile(filepath.Join(folder, "key.pub"))
			if err != nil {
				t.Fatal(err)
			}
			write("clone/build/sign.sh", string(script))
			write("clone/internal/update/signers", "strongroom "+string(public))
			must("git", "init", "-q", "clone")
			must("git", "-C", "clone", "add", ".")
			must("git", "-C", "clone", "commit", "-q", "-m", "a release")
			must("git", "-C", "clone", "tag", "v2.1.0")
			commit := must("git", "-C", "clone", "rev-parse", "HEAD")
			if test.moved {
				commit = strings.Repeat("0", 40)
			}

			files := map[string]string{dmg: "for macOS", setup: "for Windows"}
			files["SHA256SUMS"] = sum(files[setup]) + "  " + setup + "\n" + sum(files[dmg]) + "  " + dmg + "\n"
			built := sum(files[setup]) + " " + commit + "\n" + sum(files[dmg]) + " " + commit + "\n"
			test.change(files)
			for name, content := range files {
				write("draft/"+name, content)
			}
			write("built", built)
			write("bin/gh", gh)

			out, err := run("clone/build/sign.sh", "v2.1.0", "key")
			signature, _ := os.ReadFile(filepath.Join(folder, "uploaded"))
			if signed := len(signature) > 0; signed != test.ok || (err == nil) != test.ok {
				t.Fatalf("signed: %v, %v\n%s", signed, err, out)
			}
			if !test.ok {
				return
			}
			trusted, err := parseSigners(append([]byte("strongroom "), public...))
			if err == nil {
				err = verify([]byte(files["SHA256SUMS"]), signature, trusted)
			}
			if err != nil {
				t.Error("the app does not trust it: ", err)
			}
		})
	}
}
