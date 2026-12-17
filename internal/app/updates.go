package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/IstvanCsVarga/strongroom/internal/store"
	"github.com/IstvanCsVarga/strongroom/internal/update"
)

// Updates finds newer versions. Package update does it for real.
type Updates interface {
	// Newer returns the latest release if it is newer than current, or nil.
	Newer(ctx context.Context, current string) (*update.Release, error)
}

// Update is what is known about newer versions.
type Update struct {
	Version string   `json:"version"` // the newest one, if it is newer than this one
	Problem *Problem `json:"problem"` // why the last look found nothing out
}

// Update tells whether there is a newer version, unless the user does not want
// to know. The window can call it at any time, because it asks GitHub once a
// day, or after an hour if that did not work.
func (s *Service) Update(ctx context.Context) Update {
	if s.o.Store.Get().Updates == store.NoUpdates {
		return Update{}
	}
	s.looking.Lock()
	defer s.looking.Unlock()
	if time.Now().Before(s.next) {
		return s.known
	}
	return s.look(ctx)
}

// LookForUpdate asks GitHub now, because the user wants to know.
func (s *Service) LookForUpdate(ctx context.Context) Update {
	s.looking.Lock()
	defer s.looking.Unlock()
	return s.look(ctx)
}

// look needs s.looking.
func (s *Service) look(ctx context.Context) Update {
	if s.o.Updates == nil {
		return Update{}
	}
	newest, err := s.o.Updates.Newer(ctx, s.o.Version)
	if ctx.Err() != nil {
		return s.known // nobody waits for this any more
	}
	wait := 24 * time.Hour
	if err != nil {
		wait = time.Hour
		if far := (*url.Error)(nil); errors.As(err, &far) {
			err = far.Err // without the long address
		}
		s.known.Problem = s.explain(nil, err, "")
	} else {
		s.newest, s.known = newest, Update{}
		if newest != nil {
			s.known.Version = newest.Version
		}
	}
	// Without Round, the time in which a computer sleeps would not count.
	s.next = time.Now().Add(wait).Round(0)
	return s.known
}

// ShowUpdate shows in the browser what is new.
func (s *Service) ShowUpdate() error {
	s.looking.Lock()
	newest := s.newest
	s.looking.Unlock()
	if newest == nil {
		return s.fail(nil, errors.New("there is no newer version"))
	}
	return s.fail(nil, s.o.OpenURL(newest.Page()))
}

// SetUpdates sets what to do about newer versions.
func (s *Service) SetUpdates(what string) error {
	if !slices.Contains(store.Updates, what) {
		return s.fail(nil, fmt.Errorf("there is no setting %q for newer versions", what))
	}
	return s.fail(nil, s.o.Store.Update(func(v *store.Settings) { v.Updates = what }))
}
