// Package update finds newer versions of Strongroom, and on macOS and Windows
// puts them in the place of the one that runs. It trusts a release only if the
// owner has signed its list of checksums, with a key that neither GitHub nor the
// build has.
package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	_ "embed"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	releases = "https://github.com/IstvanCsVarga/strongroom/releases/"
	// namespace says what a signature is for, so that one for something else, such
	// as a commit, does not count here.
	namespace = "strongroom-release"
	// listSize is far more than a list of checksums or a signature needs.
	listSize = 64 << 10
	// patience is for a list and its signature.
	patience = 30 * time.Second
)

// signers are the public keys that may sign a release.
//
//go:embed signers
var signers []byte

// Updater finds newer versions, and can install one when the app quits.
type Updater struct {
	client  *http.Client
	signers []ssh.PublicKey

	place  string // what a new version takes the place of, if this copy can do that
	folder string // where to get it ready

	mu       sync.Mutex // held while getting a version ready
	ready    string     // the version that Finish installs
	work     string     // what it needs for that, in folder
	again    atomic.Bool
	over     atomic.Bool                        // the app is quitting
	quitting atomic.Pointer[context.CancelFunc] // ends what holds mu
}

// New returns an updater that trusts the keys in the app. The client has to be
// one from egress.Releases.
func New(client *http.Client) (*Updater, error) {
	keys, err := parseSigners(signers)
	u := &Updater{client: client, signers: keys}
	if program, err := os.Executable(); err == nil {
		// Without a place there is nothing to get ready, and so nothing to tidy.
		if u.place = placeOf(program); u.place != "" {
			u.folder = folderFor(u.place)
		}
	}
	return u, err
}

// Release is a version that the owner has signed.
type Release struct {
	Version string
	files   map[string][sha256.Size]byte // checksums by name
}

// Page is where people can read what is new in r.
func (r *Release) Page() string { return releases + "tag/v" + r.Version }

// Newer returns the latest release if it is newer than current, or nil.
func (u *Updater) Newer(ctx context.Context, current string) (*Release, error) {
	now, ok := parseVersion(current)
	if !ok || now == (version{}) {
		return nil, errors.New("this is not a released version, so there is nothing to compare it with")
	}
	if len(u.signers) == 0 {
		return nil, errors.New("this version does not know who may sign a new one")
	}
	u.mu.Lock()
	u.tidy()
	u.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	list, err := u.read(ctx, "latest/download/SHA256SUMS")
	if err != nil {
		return nil, err
	}
	r, err := parseList(list)
	if err != nil {
		return nil, err
	}
	// By its version, because another release may have become the latest.
	signature, err := u.read(ctx, "download/v"+r.Version+"/SHA256SUMS.sig")
	if err != nil {
		return nil, fmt.Errorf("the signature is missing: %w", err)
	}
	if err := verify(list, signature, u.signers); err != nil {
		return nil, err
	}
	if latest, _ := parseVersion(r.Version); slices.Compare(latest[:], now[:]) <= 0 {
		return nil, nil
	}
	return r, nil
}

// read returns a small file.
func (u *Updater) read(ctx context.Context, path string) ([]byte, error) {
	var b bytes.Buffer
	err := u.get(ctx, path, &b, listSize)
	return b.Bytes(), err
}

// get writes a file of a release to to, but not much more than limit.
func (u *Updater) get(ctx context.Context, path string, to io.Writer, limit int64) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, releases+path, nil)
	if err != nil {
		return err
	}
	resp, err := u.client.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub answered %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	n, err := io.Copy(to, io.LimitReader(resp.Body, limit+1))
	if err == nil && n > limit {
		err = errors.New("GitHub sent more than there should be")
	}
	return err
}

type version [3]int

var versions = regexp.MustCompile(`^(0|[1-9]\d{0,5})\.(0|[1-9]\d{0,5})\.(0|[1-9]\d{0,5})$`)

func parseVersion(s string) (v version, ok bool) {
	parts := versions.FindStringSubmatch(s)
	if parts == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(parts[i+1]) // a few digits
	}
	return v, true
}

var fileName = regexp.MustCompile(`^(?:Strongroom-([\d.]+)(?:\.dmg|-setup\.exe)|strongroom_([\d.]+)_[a-z0-9]+\.(?:deb|rpm))$`)

// parseList reads what sha256sum has written. The names of the files say which
// version it is. They are part of what is signed, so nobody can pass one version
// off as another. Files that only later versions know are left out.
//
// It is strict, because somebody may have changed the list before the owner has
// signed it, in a way that the owner's tools do not notice.
func parseList(list []byte) (*Release, error) {
	r := &Release{files: map[string][sha256.Size]byte{}}
	for line := range strings.Lines(string(list)) {
		line, whole := strings.CutSuffix(line, "\n")
		sum, name, _ := strings.Cut(line, "  ")
		b, err := hex.DecodeString(sum)
		if _, twice := r.files[name]; err != nil || len(b) != sha256.Size || name == "" || twice || !whole {
			return nil, errors.New("the list of files makes no sense")
		}
		parts := fileName.FindStringSubmatch(name)
		if parts == nil {
			continue
		}
		v := parts[1] + parts[2] // one of them is empty
		if r.Version != "" && r.Version != v {
			return nil, errors.New("the list of files is for more than one version")
		}
		r.Version, r.files[name] = v, [sha256.Size]byte(b)
	}
	if _, ok := parseVersion(r.Version); !ok {
		return nil, errors.New("the list of files makes no sense")
	}
	return r, nil
}

// envelope and message are what ssh-keygen writes and signs, each after the
// letters SSHSIG. See PROTOCOL.sshsig of OpenSSH.
type envelope struct {
	Version                                            uint32
	Key, Namespace, Reserved, HashAlgorithm, Signature string
}

type message struct{ Namespace, Reserved, HashAlgorithm, Hash string }

// verify reports whether one of the trusted keys has signed text for a release.
func verify(text, signature []byte, trusted []ssh.PublicKey) error {
	block, _ := pem.Decode(signature)
	if block == nil || block.Type != "SSH SIGNATURE" {
		return errors.New("the signature cannot be read")
	}
	blob, ok := bytes.CutPrefix(block.Bytes, []byte("SSHSIG"))
	var e envelope
	var signed ssh.Signature
	if !ok || ssh.Unmarshal(blob, &e) != nil || e.Version != 1 || ssh.Unmarshal([]byte(e.Signature), &signed) != nil {
		return errors.New("the signature cannot be read")
	}
	if e.Namespace != namespace {
		return errors.New("the signature is for something else")
	}
	var hash []byte
	switch e.HashAlgorithm {
	case "sha512":
		sum := sha512.Sum512(text)
		hash = sum[:]
	case "sha256":
		sum := sha256.Sum256(text)
		hash = sum[:]
	default:
		return errors.New("the signature cannot be read")
	}
	for _, key := range trusted {
		if string(key.Marshal()) == e.Key {
			if key.Verify(append([]byte("SSHSIG"), ssh.Marshal(message{e.Namespace, e.Reserved, e.HashAlgorithm, string(hash)})...), &signed) != nil {
				return errors.New("the signature does not match")
			}
			return nil
		}
	}
	return errors.New("somebody else has signed it")
}

// parseSigners reads the format that ssh-keygen wants in an allowed_signers
// file, so that people can check a release with the same one.
func parseSigners(list []byte) ([]ssh.PublicKey, error) {
	var keys []ssh.PublicKey
	for line := range strings.Lines(string(list)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, rest, _ := strings.Cut(line, " ")
		key, _, options, _, err := ssh.ParseAuthorizedKey([]byte(rest))
		if err != nil || name != "strongroom" || len(options) > 0 || key.Type() != ssh.KeyAlgoED25519 && key.Type() != ssh.KeyAlgoSKED25519 {
			return nil, fmt.Errorf("this is no key to sign releases with: %s", line)
		}
		keys = append(keys, key)
	}
	return keys, nil
}
