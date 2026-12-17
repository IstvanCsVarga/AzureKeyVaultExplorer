//go:build !windows

package auth

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

// opener replaces the program that opens web pages with a script. It returns a
// function that waits for a page.
func opener(t *testing.T, then string) func() url.Values {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "page")
	for _, name := range []string{"open", "xdg-open"} {
		script(t, filepath.Join(dir, name), `printf '%s' "$1" > '`+file+`.new'; mv '`+file+`.new' '`+file+`'; `+then)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return func() url.Values {
		for range 1000 {
			if raw, err := os.ReadFile(file); err == nil {
				page, _ := url.Parse(string(raw))
				return page.Query()
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Error("no page was opened")
		return url.Values{}
	}
}

// On some Linux desktops the program that opens a page ends only when the
// browser does.
func TestBrowserThatStaysOpen(t *testing.T) {
	b := newBrowser(t, &entra{t: t})
	page := opener(t, "exec sleep 20")
	go func() { submit(page(), approves) }()
	start := time.Now()
	signIn(t, b)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("signing in took %v", d)
	}

	opener(t, "exec sleep 20")
	start = time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if _, _, err := b.SignIn(ctx, App{}, policy.TokenRequestOptions{}, ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want context.DeadlineExceeded", err)
	}
	if err := b.SignOut(t.Context()); err != nil {
		t.Error(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("stuck for %v", d)
	}
}

func TestNoBrowser(t *testing.T) {
	b := newBrowser(t, &entra{t: t})
	for what, prepare := range map[string]func(){
		"cannot be opened": func() { opener(t, "exit 3") },
		"not installed":    func() { t.Setenv("PATH", t.TempDir()) },
	} {
		prepare()
		start := time.Now()
		_, _, err := b.SignIn(t.Context(), App{}, policy.TokenRequestOptions{}, "")
		if err == nil || !strings.Contains(err.Error(), "could not open the browser") {
			t.Errorf("%s: got %v", what, err)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s: took %v", what, d)
		}
	}
}
