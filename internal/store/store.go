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
	TenantID         string `json:"tenantId"`
	Theme            string `json:"theme"` // system, light or dark
	ClipboardSeconds int    `json:"clipboardSeconds"`
	// Pins are vault resource IDs.
	Pins []string `json:"pins"`
	// Account identifies the browser sign-in to resume. It contains no tokens.
	Account json.RawMessage `json:"account,omitempty"`
}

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
	return st, nil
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

// SetPinned adds or removes a vault. Resource IDs are case-insensitive.
func (st *Store) SetPinned(vaultID string, pinned bool) error {
	return st.Update(func(s *Settings) {
		s.Pins = slices.DeleteFunc(s.Pins, func(p string) bool { return strings.EqualFold(p, vaultID) })
		if pinned {
			s.Pins = append(s.Pins, vaultID)
		}
	})
}

func clone(s Settings) Settings {
	s.Pins = append([]string{}, s.Pins...)
	s.Account = slices.Clone(s.Account)
	return s
}
