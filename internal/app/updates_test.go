package app

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/IstvanCsVarga/strongroom/internal/update"
)

// page is where releases come from. It counts how often somebody asks.
type page struct {
	latest string
	err    error
	asked  int
	from   string // the version that asked
}

func (p *page) Newer(ctx context.Context, current string) (*update.Release, error) {
	p.asked++
	p.from = current
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.err != nil || p.latest == "" {
		return nil, p.err
	}
	return &update.Release{Version: p.latest}, nil
}

func withUpdates(t *testing.T, saved string, p *page) *fixture {
	t.Helper()
	f := start(t, saved)
	f.o.Updates = p
	return f
}

func TestUpdate(t *testing.T) {
	p := &page{latest: "2.1.0"}
	f := withUpdates(t, "", p) // nobody has to be signed in
	if u := f.Update(t.Context()); u != (Update{Version: "2.1.0"}) || p.from != "2.0.0" {
		t.Errorf("got %+v for version %q", u, p.from)
	}
	if err := f.ShowUpdate(); err != nil || len(f.opened) != 1 || f.opened[0] != "https://github.com/IstvanCsVarga/strongroom/releases/tag/v2.1.0" {
		t.Errorf("opened %v, %v", f.opened, err)
	}
}

// The window may ask as often as it likes, and a computer may sleep for days.
func TestUpdateAsksOnceADay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &page{}
		f := withUpdates(t, "", p)
		ask := func(want int, version string) {
			t.Helper()
			if u := f.Update(t.Context()); p.asked != want || u.Version != version || (u.Problem != nil) != (p.err != nil) {
				t.Errorf("asked %d times, want %d; got %+v", p.asked, want, u)
			}
		}
		ask(1, "")
		p.latest = "2.1.0"
		time.Sleep(23 * time.Hour)
		ask(1, "")
		time.Sleep(2 * time.Hour)
		ask(2, "2.1.0")
		ask(2, "2.1.0")
		time.Sleep(25 * time.Hour)
		p.err = errors.New("no network")
		ask(3, "2.1.0") // what it knows is still true
		ask(3, "2.1.0")
		time.Sleep(time.Hour)
		p.err = nil
		ask(4, "2.1.0")
	})
}

func TestUpdateNotWanted(t *testing.T) {
	p := &page{latest: "2.1.0"}
	f := withUpdates(t, `{"updates":"off"}`, p)
	if u := f.Update(t.Context()); u != (Update{}) || p.asked > 0 {
		t.Errorf("got %+v after asking %d times", u, p.asked)
	}
	// Somebody who looks by hand does want to know.
	if u := f.LookForUpdate(t.Context()); u != (Update{Version: "2.1.0"}) {
		t.Errorf("got %+v", u)
	}
	if u := f.Update(t.Context()); u.Version != "" {
		t.Errorf("still says that %s is out", u.Version)
	}
	if err := f.SetUpdates("tell"); err != nil || !strings.Contains(f.saved(t), `"updates": "tell"`) {
		t.Errorf("%v, saved %s", err, f.saved(t))
	}
	if u := f.Update(t.Context()); u.Version != "2.1.0" {
		t.Errorf("got %+v", u)
	}
	if err := f.SetUpdates("sometimes"); err == nil {
		t.Error("accepted a setting that means nothing")
	}
}

func TestLookForUpdate(t *testing.T) {
	p := &page{}
	f := withUpdates(t, "", p)
	for want := 1; want < 4; want++ {
		if u := f.LookForUpdate(t.Context()); u.Problem != nil || p.asked != want {
			t.Errorf("asked %d times, want %d: %+v", p.asked, want, u)
		}
	}
	p.err = &url.Error{Op: "Get", URL: "https://github.com/a/long/address", Err: errors.New("no such host")}
	if u := f.LookForUpdate(t.Context()); u.Problem == nil || u.Problem.Message != "no such host" {
		t.Errorf("got %+v", u)
	}
	// Giving up is no answer, so the next one who wants to know has to ask again.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f = withUpdates(t, "", &page{latest: "2.1.0"})
	f.Update(ctx)
	if u := f.Update(t.Context()); u != (Update{Version: "2.1.0"}) {
		t.Errorf("got %+v", u)
	}
}

func TestShowUpdateWithoutOne(t *testing.T) {
	f := withUpdates(t, "", &page{})
	if err := f.ShowUpdate(); err == nil || len(f.opened) > 0 {
		t.Errorf("opened %v, %v", f.opened, err)
	}
}
