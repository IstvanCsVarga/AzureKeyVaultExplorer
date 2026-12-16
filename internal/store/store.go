// Package store keeps user preferences in a JSON file. It never holds secrets.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type Settings struct {
	// SignIn is how to sign in at the next start: cli, browser, SignedOut to
	// not try, or empty if the user never has.
	SignIn           string `json:"signIn"`
	TenantID         string `json:"tenantId"`
	Theme            string `json:"theme"`            // one of Themes
	ClipboardSeconds int    `json:"clipboardSeconds"` // 0 means never clear it
	// Pins are vault names. Azure makes sure a name exists only once.
	Pins []string `json:"pins"`
	// Account identifies the browser sign-in to resume. It contains no tokens.
	Account json.RawMessage `json:"account,omitempty"`
}

const SignedOut = "none"

// MaxClipboardSeconds is the longest a secret can be set to stay, other than
// forever.
const MaxClipboardSeconds = 3600

var Themes = []string{"system", "light", "dark"}

type Store struct {
	path string
	mu   sync.Mutex
	s    Settings
}

// Open reads settings from path, or starts from defaults if there are none. An
// unreadable file is moved aside rather than overwritten.
func Open(path string) (*Store, error) {
	st := &Store{path: path, s: defaults()}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(b, &st.s) != nil {
		st.s = defaults()
		return st, os.Rename(path, path+".bad")
	}
	st.s = repair(st.s)
	return st, nil
}

// repair replaces values that mean nothing with defaults.
func repair(s Settings) Settings {
	d := defaults()
	if !slices.Contains(Themes, s.Theme) {
		s.Theme = d.Theme
	}
	if s.ClipboardSeconds < 0 || s.ClipboardSeconds > MaxClipboardSeconds {
		s.ClipboardSeconds = d.ClipboardSeconds
	}
	if !slices.Contains([]string{"cli", "browser", SignedOut}, s.SignIn) {
		s.SignIn = d.SignIn
	}
	if s.Pins == nil {
		s.Pins = d.Pins
	}
	return s
}

func defaults() Settings {
	return Settings{Theme: "system", ClipboardSeconds: 30, Pins: []string{}}
}

func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return clone(st.s)
}

// Update applies change and writes the result to disk.
func (st *Store) Update(change func(*Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	next := clone(st.s)
	change(&next)
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(st.path), 0o700); err != nil {
		return err
	}
	// Write then rename, so a crash can't leave half a file.
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, st.path); err != nil {
		return err
	}
	st.s = next
	return nil
}

// SetPinned adds or removes a vault.
func (st *Store) SetPinned(vault string, pinned bool) error {
	return st.Update(func(s *Settings) {
		s.Pins = slices.DeleteFunc(s.Pins, func(p string) bool { return strings.EqualFold(p, vault) })
		if pinned {
			s.Pins = append(s.Pins, vault)
		}
	})
}

func clone(s Settings) Settings {
	s.Pins = append([]string{}, s.Pins...)
	s.Account = slices.Clone(s.Account)
	return s
}
