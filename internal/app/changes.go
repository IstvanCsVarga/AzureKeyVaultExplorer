package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/IstvanCsVarga/strongroom/internal/azure"
	"github.com/IstvanCsVarga/strongroom/internal/store"
)

// Question is put to the user in a dialog of the system, out of the page's
// reach. Nothing changes in Azure without a yes.
type Question struct {
	Title  string
	Text   string
	Action string // on the button that means yes
}

// alone makes sure that only one dialog is open at a time.
func (s *Service) alone(show func() error) error {
	if !s.asking.TryLock() {
		return errors.New("there is another question to answer first")
	}
	defer s.asking.Unlock()
	return show()
}

// confirmed asks the user. A yes only counts if the page still waits for it and
// nobody has signed out meanwhile.
func (s *Service) confirmed(ctx context.Context, c *connection, q Question) (yes bool, err error) {
	if s.o.Confirm == nil {
		return false, nil
	}
	err = s.alone(func() error { yes = s.o.Confirm(q); return nil })
	now, _ := s.current()
	return yes && ctx.Err() == nil && now == c, err
}

// AllowVault tells whether the window may open a vault. It may if Azure lists
// the vault. If not, the user has to say so once.
func (s *Service) AllowVault(ctx context.Context, vault string) (bool, error) {
	c, err := s.current()
	if err != nil {
		return false, err
	}
	if err := azure.CheckVault(vault); err != nil {
		return false, s.fail(c, err)
	}
	listed, err := s.allowed(ctx, c, vault)
	if listed {
		return true, nil
	}
	q := Question{"Open " + vault + "?", "Azure does not list this vault among yours.", "Open"}
	if err != nil {
		q.Text = "Azure did not send the list of your vaults, so Strongroom cannot tell whether this is one of them."
	}
	q.Text += " Open it only if you know it: whoever runs a vault can see who asks it for what."
	yes, err := s.confirmed(ctx, c, q)
	if !yes || err != nil {
		return false, s.fail(c, err)
	}
	return true, s.fail(c, s.o.Store.Update(func(v *store.Settings) { v.Opened = append(v.Opened, strings.ToLower(vault)) }))
}

// allowed has an error if it could not find out.
func (s *Service) allowed(ctx context.Context, c *connection, vault string) (bool, error) {
	if slices.ContainsFunc(s.o.Store.Get().Opened, func(opened string) bool { return strings.EqualFold(opened, vault) }) {
		return true, nil
	}
	return c.lists(ctx, vault)
}

// with returns the session for something that contacts a vault, if the window
// may do that. The vault's log tells its owner the names of what was asked for,
// so a script could otherwise send a secret to a vault of its own.
func (s *Service) with(ctx context.Context, vault string) (*connection, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	if err := azure.CheckVault(vault); err != nil {
		return nil, s.fail(c, err)
	}
	ok, err := s.allowed(ctx, c, vault)
	if !ok && err == nil {
		err = fmt.Errorf("you have not opened %s yet", vault)
	}
	if err != nil {
		return nil, s.fail(c, err)
	}
	return c, nil
}

// withListed is for changes to the vault itself, which need to know where it is.
func (s *Service) withListed(ctx context.Context, vault string) (*connection, azure.Vault, error) {
	c, err := s.with(ctx, vault)
	if err != nil {
		return nil, azure.Vault{}, err
	}
	v, ok := c.listed(vault)
	if !ok {
		return nil, v, s.fail(c, fmt.Errorf("Azure does not list %q among your vaults, so Strongroom cannot change it", vault))
	}
	return c, v, nil
}

// SaveSecret creates a secret, or adds a version to one, if the user says yes.
// It returns nil if not.
func (s *Service) SaveSecret(ctx context.Context, vault, name, value string, p azure.Properties, create bool) (*azure.Item, error) {
	c, err := s.with(ctx, vault)
	if err != nil {
		return nil, err
	}
	if err := azure.CheckItem(name, ""); err != nil {
		return nil, s.fail(c, err)
	}
	size := fmt.Sprintf("%d characters", utf8.RuneCountInString(value))
	if size == "1 characters" {
		size = "1 character"
	}
	q := Question{Title: "Create " + name + "?", Text: "In " + vault + ", with a value of " + size + ".", Action: "Create"}
	save := c.azure.CreateSecret
	if !create {
		q.Title, q.Action, save = "Save a new version of "+name+"?", "Save", c.azure.SetSecret
		q.Text += " Everything that reads this secret gets the new value."
	}
	if strings.HasSuffix(value, "\n") {
		q.Text += "\nThe value ends with a line break."
	}
	if more := describe(azure.Properties{Enabled: true}, p); more != "" {
		q.Text += "\n" + more
	}
	if yes, err := s.confirmed(ctx, c, q); !yes || err != nil {
		return nil, s.fail(c, err)
	}
	i, err := save(ctx, vault, name, value, p)
	if err != nil {
		return nil, s.fail(c, err)
	}
	return &i, nil
}

// SaveProperties changes what differs between from, which the user saw, and to.
// It returns nil if the user says no.
func (s *Service) SaveProperties(ctx context.Context, vault, name, version string, from, to azure.Properties) (*azure.Item, error) {
	c, err := s.with(ctx, vault)
	if err != nil {
		return nil, err
	}
	if err := azure.CheckItem(name, version); err != nil || version == "" {
		return nil, s.fail(c, errors.Join(err, errors.New("only a version of a secret can be changed")))
	}
	q := Question{Title: "Change " + name + "?", Text: "In " + vault + ", version " + version + ".\n" + describe(from, to), Action: "Change"}
	if yes, err := s.confirmed(ctx, c, q); !yes || err != nil {
		return nil, s.fail(c, err)
	}
	i, err := c.azure.UpdateSecret(ctx, vault, name, version, from, to)
	if err != nil {
		return nil, s.fail(c, err)
	}
	return &i, nil
}

// describe says what differs between two sets of properties, for a question. It
// quotes the only text in them that the page can choose freely.
func describe(from, to azure.Properties) string {
	var lines []string
	say := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	if from.Enabled && !to.Enabled {
		say("It is switched off, so nothing can read it.")
	} else if to.Enabled && !from.Enabled {
		say("It is switched on.")
	}
	for _, d := range []struct {
		from, to    *time.Time
		set, remove string
	}{{from.NotBefore, to.NotBefore, "is valid from", "has a start date"}, {from.Expires, to.Expires, "expires on", "expires"}} {
		if d.to != nil && (d.from == nil || !d.from.Equal(*d.to)) {
			say("It %s %s.", d.set, d.to.Local().Format("2 January 2006 at 15:04"))
		} else if d.to == nil && d.from != nil {
			say("It no longer %s.", d.remove)
		}
	}
	if from.ContentType != to.ContentType && to.ContentType != "" {
		say("Its content type is %.60q.", to.ContentType)
	} else if from.ContentType != to.ContentType {
		say("It no longer has a content type.")
	}
	if !maps.Equal(from.Tags, to.Tags) {
		say("Its tags change.")
	}
	return strings.Join(lines, "\n")
}

// GrantAccess gives the user the roles for reading everything in a listed
// vault, if they say yes.
func (s *Service) GrantAccess(ctx context.Context, vault string) (bool, error) {
	c, v, err := s.withListed(ctx, vault)
	if err != nil {
		return false, err
	}
	who := c.session.Account
	if yes, err := s.confirmed(ctx, c, Question{
		Title:  "Give yourself access to " + v.Name + "?",
		Text:   who.Name + " gets the roles Key Vault Secrets User and Key Vault Reader on this vault. That is enough to read everything in it, and lasts until somebody takes the roles away.",
		Action: "Give access",
	}); !yes || err != nil {
		return false, s.fail(c, err)
	}
	if err := c.azure.GrantReading(ctx, v, who); err != nil {
		return false, s.fail(c, err)
	}
	return true, nil
}

// AllowAddress lets the user's address through the firewall of a listed vault,
// if they say yes.
func (s *Service) AllowAddress(ctx context.Context, vault string) (bool, error) {
	c, v, err := s.withListed(ctx, vault)
	if err != nil {
		return false, err
	}
	// The vault itself says which address it sees. The page could name any.
	secrets, err := c.azure.List(v.Name, azure.Secret)
	if err == nil {
		_, err = secrets.Next(ctx)
	}
	p := azure.Explain(err)
	if p == nil {
		return true, nil // it lets the user in by now
	}
	if p.Reason != azure.Firewall {
		return false, s.fail(c, err)
	}
	if err := azure.CheckAddress(p.Address); err != nil {
		return false, s.fail(c, err)
	}
	if yes, err := s.confirmed(ctx, c, Question{
		Title:  "Let " + p.Address + " through the firewall of " + v.Name + "?",
		Text:   "Everyone who shares this address with you, for example in the same office, can then connect to the vault. They still have to sign in. The other rules stay as they are.",
		Action: "Add rule",
	}); !yes || err != nil {
		return false, s.fail(c, err)
	}
	if err := c.azure.AllowAddress(ctx, v, p.Address); err != nil {
		return false, s.fail(c, err)
	}
	return true, nil
}

// Exported is a file the user has saved.
type Exported struct {
	File string `json:"file"` // without its folder
	// Seconds is how long the file's password stays on the clipboard: 0 means
	// for good, or that there is none.
	Seconds int `json:"seconds"`
}

// ExportKey saves the public part of a key. It returns nil if the user doesn't
// choose a place for it.
func (s *Service) ExportKey(ctx context.Context, vault, name, version string) (*Exported, error) {
	c, err := s.with(ctx, vault)
	if err != nil {
		return nil, err
	}
	info, err := c.azure.KeyDetails(ctx, vault, name, version)
	if err == nil && info.PublicKey == "" {
		err = fmt.Errorf("Strongroom cannot export a key of the kind %s", info.Type)
	}
	if err != nil {
		return nil, s.fail(c, err)
	}
	path, err := s.export(ctx, c, "Save the public key of "+name, name+".pem", []byte(info.PublicKey))
	if path == "" {
		return nil, s.fail(c, err)
	}
	return &Exported{File: filepath.Base(path)}, nil
}

// ExportCertificate saves a certificate, also with its private key. Such a file
// needs a password, which goes to the clipboard and never to the window. It
// returns nil if the user doesn't choose a place.
func (s *Service) ExportCertificate(ctx context.Context, vault, name, version string, private bool) (*Exported, error) {
	c, err := s.with(ctx, vault)
	if err != nil {
		return nil, err
	}
	if !private {
		info, err := c.azure.CertificateDetails(ctx, vault, name, version)
		if err != nil {
			return nil, s.fail(c, err)
		}
		path, err := s.export(ctx, c, "Save the certificate "+name, name+".crt", []byte(info.PEM))
		if path == "" {
			return nil, s.fail(c, err)
		}
		return &Exported{File: filepath.Base(path)}, nil
	}

	file, password, err := c.azure.PrivateCertificate(ctx, vault, name, version)
	if err != nil {
		return nil, s.fail(c, err)
	}
	path, err := s.export(ctx, c, "Save "+name+" with its private key", name+".pfx", file)
	if path == "" {
		return nil, s.fail(c, err)
	}
	seconds, err := s.toClipboard(c, s.copies.Add(1), password.Reveal())
	if err != nil {
		_ = os.Remove(path) // nobody could ever open it
		return nil, s.fail(c, err)
	}
	c.keepPassword(password)
	return &Exported{filepath.Base(path), seconds}, nil
}

// CopyPassword puts the password of the certificate that was exported last on
// the clipboard once more.
func (s *Service) CopyPassword() (int, error) {
	c, err := s.current()
	if err != nil {
		return 0, err
	}
	password := c.lastPassword().Reveal()
	if password == "" {
		return 0, s.fail(c, errors.New("nothing has been exported with a password yet"))
	}
	seconds, err := s.toClipboard(c, s.copies.Add(1), password)
	return seconds, s.fail(c, err)
}

// export writes a file to where the user wants it, readable only by them. The
// path is empty if they don't want it, or if it failed.
func (s *Service) export(ctx context.Context, c *connection, title, name string, content []byte) (path string, err error) {
	if s.o.SavePath == nil {
		return "", nil
	}
	err = s.alone(func() error { path, err = s.o.SavePath(title, name); return err })
	if now, _ := s.current(); err != nil || path == "" || ctx.Err() != nil || now != c {
		return "", err
	}
	// Not by way of a temporary file: macOS lets the app write to the path that
	// was chosen, and not next to it.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	_ = f.Chmod(0o600) // an older file may be open to others. Some disks know no permissions
	_, err = f.Write(content)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return "", errors.Join(err, os.Remove(path)) // rather none than half of it
	}
	return path, nil
}
