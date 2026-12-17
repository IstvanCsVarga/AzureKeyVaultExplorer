package update

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/IstvanCsVarga/strongroom/internal/egress"
)

// owner makes releases and signs them, as ssh-keygen would.
type owner struct{ ssh.Signer }

func newOwner(t *testing.T) owner {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return owner{signer}
}

func (o owner) sign(t *testing.T, namespace, text string) string {
	t.Helper()
	sum := sha512.Sum512([]byte(text))
	signed, err := o.Sign(rand.Reader, slices.Concat([]byte("SSHSIG"), ssh.Marshal(message{namespace, "", "sha512", string(sum[:])})))
	if err != nil {
		t.Fatal(err)
	}
	blob := slices.Concat([]byte("SSHSIG"), ssh.Marshal(envelope{1, string(o.PublicKey().Marshal()), namespace, "", "sha512", string(ssh.Marshal(signed))}))
	return string(pem.EncodeToMemory(&pem.Block{Type: "SSH SIGNATURE", Bytes: blob}))
}

// sums lists a release whose files hold their own names.
func sums(version string) string {
	var s strings.Builder
	for _, name := range []string{"Strongroom-%s-setup.exe", "Strongroom-%s.dmg", "strongroom_%s_amd64.deb"} {
		name = fmt.Sprintf(name, version)
		fmt.Fprintf(&s, "%x  %s\n", sha256.Sum256([]byte(name)), name)
	}
	return s.String()
}

// github stands in for the releases page and the host that has the files.
type github struct {
	latest string
	files  map[string]string // by version and name
	asked  []string
	err    error
	then   func()                // runs once a file has been sent
	stall  func(context.Context) // runs before a file is sent
}

func (g *github) publish(t *testing.T, version string, by owner) {
	t.Helper()
	g.latest = version
	if g.files == nil {
		g.files = map[string]string{}
	}
	list := sums(version)
	g.files["v"+version+"/SHA256SUMS"] = list
	g.files["v"+version+"/SHA256SUMS.sig"] = by.sign(t, namespace, list)
	for line := range strings.Lines(list) {
		name := strings.TrimSpace(line[66:])
		g.files["v"+version+"/"+name] = name
	}
}

func (g *github) RoundTrip(r *http.Request) (*http.Response, error) {
	g.asked = append(g.asked, r.URL.String())
	answer := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Status: fmt.Sprint(status, " ", http.StatusText(status)), Header: http.Header{"Content-Type": {"text/plain"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	to := func(address string) (*http.Response, error) {
		resp, err := answer(302, "")
		resp.Header.Set("Location", address)
		resp.Header.Set("Content-Type", "text/html; charset=utf-8") // as GitHub does
		return resp, err
	}
	if err := cmp.Or(g.err, r.Context().Err()); err != nil {
		return nil, err
	}
	address := r.URL.String()
	if name, ok := strings.CutPrefix(address, "https://github.com/IstvanCsVarga/strongroom/releases/latest/download/"); ok {
		return to("https://github.com/IstvanCsVarga/strongroom/releases/download/v" + g.latest + "/" + name)
	}
	if file, ok := strings.CutPrefix(address, "https://github.com/IstvanCsVarga/strongroom/releases/download/"); ok {
		if _, there := g.files[file]; there {
			return to("https://release-assets.githubusercontent.com/" + file + "?sig=abc")
		}
	}
	if body, there := g.files[strings.TrimPrefix(r.URL.Path, "/")]; there && r.URL.Host == "release-assets.githubusercontent.com" {
		if g.then != nil {
			g.then()
		}
		if g.stall != nil {
			g.stall(r.Context())
			return nil, context.Cause(r.Context())
		}
		return answer(200, body)
	}
	return answer(404, "Not Found")
}

func newUpdater(g *github, trusted ...owner) *Updater {
	s := &Updater{client: egress.Releases(g)}
	for _, o := range trusted {
		s.signers = append(s.signers, o.PublicKey())
	}
	return s
}

// What ssh-keygen has signed is what the owner's releases will look like.
func TestSignatureOfSSHKeygen(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	trusted, err := parseSigners(read("signers"))
	if err != nil || len(trusted) != 1 {
		t.Fatalf("got %d keys, %v", len(trusted), err)
	}
	list, signature := read("SHA256SUMS"), read("SHA256SUMS.sig")
	if err := verify(list, signature, trusted); err != nil {
		t.Error(err)
	}
	if err := verify(append(list, '\n'), signature, trusted); err == nil {
		t.Error("accepted a list that has changed")
	}
}

func TestNewer(t *testing.T) {
	o := newOwner(t)
	for _, test := range []struct{ latest, current, want string }{
		{"2.1.0", "2.0.0", "2.1.0"},
		{"2.0.10", "2.0.9", "2.0.10"},
		{"10.0.0", "9.9.9", "10.0.0"},
		{"2.0.0", "2.0.0", ""},
		// Whoever decides what is the latest must not bring back an old flaw.
		{"2.0.9", "2.0.10", ""},
		{"1.9.9", "2.0.0", ""},
	} {
		g := &github{}
		g.publish(t, test.latest, o)
		r, err := newUpdater(g, o).Newer(t.Context(), test.current)
		if err != nil {
			t.Errorf("%s after %s: %v", test.latest, test.current, err)
			continue
		}
		got := ""
		if r != nil {
			got = r.Version
		}
		if got != test.want {
			t.Errorf("%s is out and %s runs: got %q, want %q", test.latest, test.current, got, test.want)
		}
	}
}

func TestNewerTrustsOnlyTheOwner(t *testing.T) {
	o, spare, stranger := newOwner(t), newOwner(t), newOwner(t)
	const list, signature = "v2.1.0/SHA256SUMS", "v2.1.0/SHA256SUMS.sig"
	for name, test := range map[string]struct {
		change func(files map[string]string)
		ok     bool
	}{
		"as it was published": {func(map[string]string) {}, true},
		"the spare key":       {func(f map[string]string) { f[signature] = spare.sign(t, namespace, f[list]) }, true},
		"a stranger's key":    {func(f map[string]string) { f[signature] = stranger.sign(t, namespace, f[list]) }, false},
		"another file":        {func(f map[string]string) { f[list] = strings.Replace(f[list], "0", "1", 1) }, false},
		// Such as a commit, which the owner may sign with the same key.
		"a signature for something else": {func(f map[string]string) { f[signature] = o.sign(t, "git", f[list]) }, false},
		"no signature":                   {func(f map[string]string) { delete(f, signature) }, false},
		"an empty signature":             {func(f map[string]string) { f[signature] = "" }, false},
		"half a signature":               {func(f map[string]string) { f[signature] = f[signature][:150] }, false},
		// Its name says that it is new, and everything in it is old.
		"an older release under a new name": {func(f map[string]string) {
			f[list] = sums("2.0.0")
			f[signature] = o.sign(t, namespace, f[list])
		}, false},
		"a signed list without files": {func(f map[string]string) {
			f[list] = "nothing\n"
			f[signature] = o.sign(t, namespace, f[list])
		}, false},
		"a list without an end": {func(f map[string]string) {
			f[list] = strings.Repeat(f[list], 1000)
			f[signature] = o.sign(t, namespace, f[list])
		}, false},
	} {
		g := &github{}
		g.publish(t, "2.1.0", o)
		test.change(g.files)
		r, err := newUpdater(g, o, spare).Newer(t.Context(), "2.0.0")
		if found := r != nil; found != test.ok || (err == nil) != test.ok && name != "an older release under a new name" {
			t.Errorf("%s: found %v, %v", name, r, err)
		}
	}
}

func TestListsOfFiles(t *testing.T) {
	for _, bad := range []string{
		"", "\n", "nothing",
		sums("2.1.0") + sums("2.2.0"),
		sums("2.1.0") + "\n",
		sums("2.1"), sums("2.1.0-rc1"), sums("02.1.0"), sums("2.1.99999999999999999999"),
		sums("2.1.0")[1:],
		sums("2.1.0")[2:],
		strings.TrimSuffix(sums("2.1.0"), "\n"),
		// Of two, nobody can tell which one the owner had in mind.
		sums("2.1.0") + strings.Repeat("0", 64) + "  Strongroom-2.1.0.dmg\n",
		strings.ReplaceAll(sums("2.1.0"), "trongroom", "omething"),
	} {
		if r, err := parseList([]byte(bad)); err == nil {
			t.Errorf("%q: got %v", bad, r)
		}
	}
	// One day there will be files that this version has never heard of.
	for _, name := range []string{"Strongroom-2.1.0.AppImage", "Strongroom-9.9.9-rc1.dmg", "../Strongroom-9.9.9.dmg", "notes.txt"} {
		r, err := parseList([]byte(sums("2.1.0") + strings.Repeat("0", 64) + "  " + name + "\n"))
		if err != nil || r.Version != "2.1.0" || len(r.files) != 3 {
			t.Errorf("with %s: got %v, %v", name, r, err)
		}
	}
}

// A release can come out between the two requests.
func TestNewerWhileOneIsPublished(t *testing.T) {
	o := newOwner(t)
	g := &github{}
	g.publish(t, "2.2.0", o)
	g.publish(t, "2.1.0", o)
	g.then = func() { g.latest = "2.2.0" }
	if r, err := newUpdater(g, o).Newer(t.Context(), "2.0.0"); err != nil || r.Version != "2.1.0" {
		t.Errorf("got %v, %v", r, err)
	}
}

func TestNewerWithoutAKey(t *testing.T) {
	g := &github{}
	g.publish(t, "2.1.0", newOwner(t))
	if r, err := newUpdater(g).Newer(t.Context(), "2.0.0"); r != nil || err == nil {
		t.Errorf("trusted somebody without knowing the owner: %v, %v", r, err)
	}
	if len(g.asked) > 0 {
		t.Errorf("asked %v for nothing", g.asked)
	}
}

// Somebody's own build has no version that could be compared.
func TestNewerForOwnBuilds(t *testing.T) {
	o := newOwner(t)
	for _, current := range []string{"dev", "0.0.0", "", "2.0", "2.0.0-rc1", "v2.0.0"} {
		g := &github{}
		g.publish(t, "2.1.0", o)
		if r, err := newUpdater(g, o).Newer(t.Context(), current); r != nil || err == nil || len(g.asked) > 0 {
			t.Errorf("%q: got %v, %v after asking %v", current, r, err, g.asked)
		}
	}
}

func TestNewerWithoutAnAnswer(t *testing.T) {
	o := newOwner(t)
	g := &github{err: errors.New("no network")}
	if r, err := newUpdater(g, o).Newer(t.Context(), "2.0.0"); r != nil || err == nil {
		t.Errorf("got %v, %v", r, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	g = &github{}
	g.publish(t, "2.1.0", o)
	if _, err := newUpdater(g, o).Newer(ctx, "2.0.0"); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v after it was cancelled", err)
	}
}

// The keys in the app are the only ones it trusts, so nobody should add one by
// accident, nor one that is weak.
func TestSigners(t *testing.T) {
	o := newOwner(t)
	line := "strongroom " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(o.PublicKey())))
	for text, want := range map[string]int{
		"":                                0,
		"# a comment\n\n":                 0,
		line:                              1,
		"# the owner's\n" + line + "\n\n": 1,
		line + "\n" + line:                2,
	} {
		if keys, err := parseSigners([]byte(text)); err != nil || len(keys) != want {
			t.Errorf("%q: got %d keys, %v", text, len(keys), err)
		}
	}
	for _, bad := range []string{
		"strongroom",
		"strongroom ssh-ed25519 AAAA",
		strings.TrimPrefix(line, "strongroom "),
		"strongroom ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAAAgQ==",
		// The app does not know what these mean, so it must not act as if.
		strings.Replace(line, " ", ` valid-before="20200101" `, 1),
	} {
		if keys, err := parseSigners([]byte(bad)); err == nil {
			t.Errorf("%q: got %d keys and no error", bad, len(keys))
		}
	}
	if _, err := parseSigners(signers); err != nil {
		t.Error("the app's own list: ", err)
	}
}
