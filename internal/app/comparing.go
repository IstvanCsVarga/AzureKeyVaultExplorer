package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/IstvanCsVarga/strongroom/internal/azure"
)

// Differing says what the lists of two vaults tell differently about a secret
// that both have.
type Differing struct {
	Expires     bool `json:"expires"`
	Enabled     bool `json:"enabled"`
	ContentType bool `json:"contentType"`
	Tags        bool `json:"tags"`
}

// Verdict is all that Go tells about the two values of a name. An empty one
// means that they were not compared: nobody has asked for it, only one vault
// has the name, or the reading has ended before.
type Verdict string

const (
	Same      Verdict = "same"
	Different Verdict = "different"
	// Nobody knows about the rest, because Strongroom has not compared the two.
	Off     Verdict = "disabled"    // in one of the vaults, and Azure gives out no value then
	Private Verdict = "certificate" // it belongs to one, and holds its private key
	Gone    Verdict = "gone"        // deleted from one of the vaults since its list was read
)

// Compared is a name that a secret has in one of two vaults, or in both.
type Compared struct {
	Name string `json:"name"` // as the first vault spells it, if that has it
	// One and Other are the secret as the list of each vault has it: with its
	// dates, its content type and its tags, and without a value. Nil means that
	// the vault has none by this name.
	One     *azure.Item `json:"one"`
	Other   *azure.Item `json:"other"`
	Differs Differing   `json:"differs"`
	Values  Verdict     `json:"values"`
}

// Comparison is what two vaults have, name by name.
type Comparison struct {
	Rows []Compared `json:"rows"`
	// Problem is why there are no rows, or why the reading of values has ended
	// early. Vault is the one of the two that it is about, and Failed the secret
	// whose value that vault did not give out. A problem that is not Azure's has
	// neither.
	Failed  string   `json:"failed"`
	Vault   string   `json:"vault"`
	Problem *Problem `json:"problem"`
}

// Compare puts the lists of secrets of two vaults together: one row for each
// name, with where it is and what the two lists say differently about it. It
// reads no value and asks the user nothing.
func (s *Service) Compare(ctx context.Context, one, other string) (Comparison, error) {
	c, one, other, err := s.pair(ctx, one, other)
	if err != nil {
		return Comparison{}, err
	}
	rows, vault, err := c.compare(ctx, one, other)
	if err != nil {
		return Comparison{Vault: vault, Problem: s.explain(c, err, "")}, nil
	}
	return Comparison{Rows: rows}, nil
}

// CompareValues does what Compare does, and then tells for each secret that
// both vaults have whether its two values are the same, if the user says yes.
// It returns nil if they don't. Go reads the current version from each vault
// and compares the two, and only after the yes. Of that the window gets one
// word for each name, and never a value. Nothing is kept.
//
// The window takes no part in choosing what is read: it names two vaults that
// it may reach, and Go reads what both of them list. Like anything that only
// reads, this ends early if the window gives up on it.
func (s *Service) CompareValues(ctx context.Context, one, other string) (*Comparison, error) {
	c, one, other, err := s.pair(ctx, one, other)
	if err != nil {
		return nil, err
	}
	// One at a time in a session, so that Comparing is about that one. Once it is
	// over there is nothing to tell of it: the window would take that for the
	// progress of the next one.
	if !c.comparing.TryLock() {
		return nil, s.fail(c, errors.New("Strongroom is already comparing values"))
	}
	defer func() {
		c.reads(0, 0)
		c.comparing.Unlock()
	}()

	rows, vault, err := c.compare(ctx, one, other)
	if err != nil {
		return &Comparison{Vault: vault, Problem: s.explain(c, err, "")}, nil
	}
	done := &Comparison{Rows: rows}
	var both []*Compared
	var names, left []string
	for n := range rows {
		switch r := &rows[n]; {
		case r.One == nil || r.Other == nil:
		case r.One.Managed || r.Other.Managed:
			r.Values, left = Private, append(left, r.Name)
		case !r.One.Enabled || !r.Other.Enabled:
			r.Values, left = Off, append(left, r.Name)
		default:
			both, names = append(both, r), append(names, r.Name)
		}
	}
	if len(both) == 0 {
		return done, nil
	}
	q := Question{fmt.Sprintf("Compare the values of %d secrets?", len(names)), "In " + one + " and " + other + ": " + some(names) + ".\nStrongroom reads the current value of each from both vaults", "Compare"}
	if len(names) == 1 {
		q.Title, q.Text = "Compare the values of "+names[0]+"?", "In "+one+" and "+other+".\nStrongroom reads its current value from both vaults"
	}
	q.Text += ", and the logs of both will show that. It only tells you whether the two values are the same: no value is shown or kept."
	if len(left) > 0 {
		q.Text += fmt.Sprintf("\nLeft out, because they are disabled or belong to a certificate: %d (%s).", len(left), few(left))
	}
	if yes, err := s.confirmed(ctx, c, q); !yes || err != nil {
		return nil, s.fail(c, err)
	}

	// The yes was for these secrets, so no list is read again: what a vault has
	// got meanwhile is not compared.
	for n, r := range both {
		c.reads(n, len(both))
		if now, _ := s.current(); now != c {
			done.Problem = s.explain(c, errMeanwhile, "")
			return done, nil
		}
		var ours, theirs azure.Value
		var here, there azure.Item
		var err1, err2 error
		var wg sync.WaitGroup
		wg.Go(func() { ours, here, err1 = c.azure.TypedSecret(ctx, one, r.One.Name, "") })
		wg.Go(func() { theirs, there, err2 = c.azure.TypedSecret(ctx, other, r.Other.Name, "") })
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return nil, s.fail(c, err) // the window has given up, and hears nothing
		}
		// A secret can have changed since the lists were read. Whatever else keeps
		// a vault from giving out a value would only do so again.
		for _, tried := range []struct {
			vault, name string
			err         error
		}{{one, r.One.Name, err1}, {other, r.Other.Name, err2}} {
			switch p := s.explain(c, tried.err, ""); {
			case p == nil:
			case p.Reason == azure.Disabled:
				r.Values = Off
			case p.Reason == azure.NotFound:
				r.Values = Gone
			default:
				done.Failed, done.Vault, done.Problem = tried.name, tried.vault, p
				return done, nil
			}
		}
		switch {
		case r.Values != "":
		case here.Managed || there.Managed: // only the answer with the value says so
			r.Values = Private
		case same(ours.Reveal(), theirs.Reveal()):
			r.Values = Same
		default:
			r.Values = Different
		}
	}
	return done, nil
}

// Comparing tells how far the comparison of values has come that runs. If none
// does, that is nothing.
func (s *Service) Comparing() Progress {
	c, err := s.current()
	if err != nil {
		return Progress{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.read
}

// reads notes how far a comparison of values has come.
func (c *connection) reads(done, of int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.read = Progress{done, of}
}

// pair returns the session for something that reads two vaults, and their
// names as Azure spells them. The window may reach both, as with everything
// that contacts a vault.
func (s *Service) pair(ctx context.Context, one, other string) (*connection, string, string, error) {
	c, err := s.with(ctx, one)
	if err == nil {
		_, err = s.with(ctx, other)
	}
	if err != nil {
		return nil, "", "", err
	}
	if strings.EqualFold(one, other) {
		return nil, "", "", s.fail(c, errors.New("a vault can only be compared with another one"))
	}
	return c, c.spelled(one), c.spelled(other), nil
}

// spelled is a vault's name as Azure lists it. One that it does not list is in
// lower case.
func (c *connection) spelled(vault string) string {
	if v, ok := c.listed(vault); ok {
		return v.Name
	}
	return strings.ToLower(vault)
}

// compare reads the lists of secrets of two vaults, both at the same time and
// no value, and puts them together by name. With an error it tells which of
// the two vaults has not shown its list.
func (c *connection) compare(ctx context.Context, one, other string) ([]Compared, string, error) {
	var ours, theirs []azure.Item
	var err1, err2 error
	var wg sync.WaitGroup
	wg.Go(func() { ours, err1 = c.secrets(ctx, one) })
	wg.Go(func() { theirs, err2 = c.secrets(ctx, other) })
	wg.Wait()
	if err1 != nil {
		return nil, one, err1
	}
	if err2 != nil {
		return nil, other, err2
	}
	// Names are the same in any case. A list can give one twice, if its vault
	// changes between two pages of it: the first time counts.
	rows := map[string]*Compared{}
	for _, i := range ours {
		if rows[strings.ToLower(i.Name)] == nil {
			rows[strings.ToLower(i.Name)] = &Compared{Name: i.Name, One: &i}
		}
	}
	for _, i := range theirs {
		r := rows[strings.ToLower(i.Name)]
		if r == nil {
			rows[strings.ToLower(i.Name)] = &Compared{Name: i.Name, Other: &i}
			continue
		}
		if r.Other != nil {
			continue
		}
		r.Other = &i
		a, b := r.One, r.Other
		r.Differs = Differing{
			Expires:     (a.Expires == nil) != (b.Expires == nil) || a.Expires != nil && !a.Expires.Equal(*b.Expires),
			Enabled:     a.Enabled != b.Enabled,
			ContentType: a.ContentType != b.ContentType,
			Tags:        !maps.Equal(a.Tags, b.Tags),
		}
	}
	all := make([]Compared, 0, len(rows))
	for _, name := range slices.Sorted(maps.Keys(rows)) {
		all = append(all, *rows[name])
	}
	return all, "", nil
}

// same tells whether two values are the same. How long that takes depends on
// how long they are, and not on what is in them or on where they differ.
func same(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}
