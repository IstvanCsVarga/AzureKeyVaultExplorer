package auth

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/AzureAD/microsoft-authentication-extensions-for-go/cache/accessor"
)

func damageTokens(t *testing.T, name string) {
	t.Helper()
	item, err := accessor.New(name, accessor.WithAccount("MSALCache"))
	if err != nil {
		t.Fatal(err)
	}
	if err := item.Write(t.Context(), []byte(`{"RefreshToken":`)); err != nil {
		t.Fatal(err)
	}
}

// storedByAnother replaces an item by one of another app. This tool of macOS
// makes items that only itself may read.
func storedByAnother(t *testing.T, name string) {
	t.Helper()
	if err := deleteSecret(name); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("security", "add-generic-password", "-a", "MSALCache", "-s", name, "-w", "made up").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

// To macOS, each version of an app is another app, unless it is signed with a
// certificate from Apple. It would ask the user for a password before it hands
// over what another version has stored, right after an update.
func TestTokensOfAnotherVersion(t *testing.T) {
	e := &entra{t: t}
	b := newBrowser(t, e)
	pages := userSignsIn(t, approves)
	_, account := signIn(t, b)

	start := time.Now()
	e.set(func() { e.offline = errors.New("no such host") }) // which says nothing about the sign-in
	for _, name := range []string{b.store, b.store + ".cae"} {
		storedByAnother(t, name)
		b = restart(b)
		var need *SignInRequiredError
		if _, err := b.Resume(t.Context(), App{}, account, contoso); !errors.As(err, &need) || !strings.Contains(err.Error(), "another version of Strongroom") {
			t.Errorf("%s: got %v", name, err)
		}
		if areForeign(b.store) {
			t.Errorf("%s: still there when Microsoft's library starts to read", name)
		}
	}
	e.set(func() { e.offline = nil })
	storedByAnother(t, b.store)
	_, account = signIn(t, b)
	if _, err := restart(b).Resume(t.Context(), App{}, account, contoso); err != nil {
		t.Error(err)
	}
	if n := len(pages()); n != 2 {
		t.Errorf("the user had to sign in %d times, want 2", n)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v, so macOS has asked the user", d)
	}
}
