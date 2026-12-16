//go:build !windows

package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity/cache"

	"github.com/IstvanCsVarga/strongroom/internal/egress"
)

// entra stands in for login.microsoftonline.com. The real SDK talks to it, so
// these tests cover what azidentity actually does, including how it stores
// tokens.
type entra struct {
	t *testing.T

	mu      sync.Mutex
	hosts   []string
	grants  []grant
	offline error
	status  int                // answer token requests with this status
	refuse  func(grant) string // OAuth error code, "" to issue a token
	stall   chan struct{}      // closed when a refresh arrives, which then waits to be cancelled
	garble  bool               // answer with a token nobody can read
}

type grant struct{ Kind, Tenant, Scope string }

func (e *entra) RoundTrip(r *http.Request) (*http.Response, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.hosts = append(e.hosts, r.URL.Host)
	if e.offline != nil {
		return nil, e.offline
	}
	tenant, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	base := "https://login.microsoftonline.com/" + tenant
	switch path {
	case "discovery/instance":
		return reply(r, 200, map[string]any{
			"tenant_discovery_endpoint": "https://login.microsoftonline.com/organizations/v2.0/.well-known/openid-configuration",
			"metadata": []any{map[string]any{
				"preferred_network": "login.microsoftonline.com", "preferred_cache": "login.windows.net",
				"aliases": []string{"login.microsoftonline.com", "login.windows.net"},
			}},
		})
	case "v2.0/.well-known/openid-configuration":
		return reply(r, 200, map[string]any{
			"authorization_endpoint": base + "/oauth2/v2.0/authorize",
			"token_endpoint":         base + "/oauth2/v2.0/token",
			"issuer":                 base + "/v2.0",
		})
	case "oauth2/v2.0/token":
		return e.token(r, tenant)
	}
	e.t.Errorf("unexpected request to %s", r.URL)
	return reply(r, 404, map[string]any{})
}

func (e *entra) token(r *http.Request, tenant string) (*http.Response, error) {
	body, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(body))
	scope := strings.Fields(form.Get("scope"))[0]
	g := grant{form.Get("grant_type"), tenant, scope}
	e.grants = append(e.grants, g)
	if e.stall != nil && g.Kind == "refresh_token" {
		close(e.stall)
		<-r.Context().Done()
		// The answer arrives anyway, just as the user signs out.
	}
	if e.status != 0 {
		return reply(r, e.status, map[string]any{})
	}
	if e.refuse != nil {
		if code := e.refuse(g); code != "" {
			return reply(r, 400, map[string]any{"error": code, "error_description": "AADSTS50076: more proof needed."})
		}
	}
	if tenant == "organizations" {
		tenant = string(contoso)
	}
	claims := map[string]any{"tid": tenant, "oid": "oid-in-" + tenant, "upn": "ana@contoso.com", "scope": scope}
	id := map[string]any{
		"tid": tenant, "oid": "oid-in-" + tenant, "preferred_username": "ana@contoso.com", "sub": "s",
		"iss": "https://login.microsoftonline.com/" + tenant + "/v2.0", "aud": form.Get("client_id"),
	}
	info, _ := json.Marshal(map[string]string{"uid": "ana", "utid": string(contoso)})
	idToken := jwt(e.t, id)
	if e.garble {
		idToken = "not a token"
	}
	return reply(r, 200, map[string]any{
		"token_type": "Bearer", "expires_in": 3600, "scope": scope,
		"access_token": jwt(e.t, claims), "refresh_token": "refresh-" + rand.Text(), "id_token": idToken,
		"client_info": base64.RawURLEncoding.EncodeToString(info),
	})
}

func reply(r *http.Request, status int, body any) (*http.Response, error) {
	b, _ := json.Marshal(body)
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Request: r, ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(b))),
	}, nil
}

func (e *entra) set(change func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	change()
}

// newBrowser returns a Browser with its own token store, which is removed when
// the test ends.
func newBrowser(t *testing.T, e *entra) *Browser {
	t.Helper()
	name := "strongroom-test-" + rand.Text()
	if _, err := cache.New(&cache.Options{Name: name}); err != nil {
		t.Skip("no protected storage here:", err)
	}
	t.Cleanup(func() {
		if err := deleteTokens(context.Background(), name); err != nil {
			t.Error(err)
		}
	})
	return restart(&Browser{store: name, client: egress.New(e)})
}

// restart returns what a newly started app would have.
func restart(b *Browser) *Browser { return newBrowserWith(b.store, b.client) }

// userSignsIn replaces the system's browser with a user who finishes the
// sign-in, and returns the pages it was asked to open. A nil answer leaves the
// page open.
func userSignsIn(t *testing.T, answer func(page url.Values) url.Values) func() []*url.URL {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"open", "xdg-open"} {
		script(t, filepath.Join(dir, name), `f=$(mktemp "$(dirname "$0")/page.XXXXXX"); printf '%s' "$1" > "$f"; mv "$f" "$f.url"`)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	var mu sync.Mutex
	var pages []*url.URL
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
			files, _ := filepath.Glob(filepath.Join(dir, "*.url"))
			for _, f := range files {
				raw, _ := os.ReadFile(f)
				_ = os.Remove(f)
				page, err := url.Parse(string(raw))
				if err != nil {
					t.Error(err)
					continue
				}
				mu.Lock()
				pages = append(pages, page)
				mu.Unlock()
				if answer == nil {
					continue
				}
				if resp, err := http.PostForm(page.Query().Get("redirect_uri"), answer(page.Query())); err == nil {
					resp.Body.Close()
				}
			}
		}
	}()
	return func() []*url.URL {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(pages)
	}
}

func approves(page url.Values) url.Values {
	return url.Values{"code": {"the-code"}, "state": {page.Get("state")}}
}

func signIn(t *testing.T, b *Browser) (*Session, json.RawMessage) {
	t.Helper()
	s, account, err := b.SignIn(t.Context(), policy.TokenRequestOptions{}, "")
	if err != nil {
		t.Fatal(err)
	}
	return s, account
}

func token(t *testing.T, s *Session, scope string) error {
	t.Helper()
	tk, err := s.Credential().GetToken(t.Context(), policy.TokenRequestOptions{Scopes: []string{scope}})
	if err == nil && tk.Token == "" {
		t.Error("no error, but no token either")
	}
	return err
}

func TestBrowserSignIn(t *testing.T) {
	// This variable would send the user's password somewhere else.
	t.Setenv("AZURE_AUTHORITY_HOST", "https://evil.example/")
	e := &entra{t: t}
	b := newBrowser(t, e)
	pages := userSignsIn(t, approves)

	s, account := signIn(t, b)
	if s.Method != MethodBrowser || s.Tenant != contoso || s.Account.Name != "ana@contoso.com" || s.Account.ObjectID != "oid-in-"+string(contoso) {
		t.Errorf("got %+v", s)
	}
	page := pages()[0]
	if !strings.HasPrefix(page.String(), "https://login.microsoftonline.com/organizations/") {
		t.Errorf("opened %s", page)
	}
	if q := page.Query(); q.Get("code_challenge_method") != "S256" || q.Get("state") == "" {
		t.Errorf("sign-in is missing PKCE or state: %s", page)
	}

	// One sign-in has to cover Key Vault and other tenants as well.
	if err := token(t, s, vaultScope); err != nil {
		t.Error(err)
	}
	other, err := s.Switch(t.Context(), fabrikam)
	if err != nil {
		t.Fatal(err)
	}
	if other.Account.ObjectID != "oid-in-"+string(fabrikam) {
		t.Errorf("got %+v after switching", other.Account)
	}
	if n := len(pages()); n != 1 {
		t.Errorf("opened the browser %d times, want 1", n)
	}

	if strings.Contains(string(account), "refresh") || strings.Contains(string(account), "eyJ") {
		t.Errorf("the account record contains a token: %s", account)
	}
	for _, host := range e.hosts {
		if host != "login.microsoftonline.com" {
			t.Errorf("contacted %s", host)
		}
	}
}

// When Azure asks for more proof, only a sign-in for that same scope, tenant
// and claims satisfies it.
func TestBrowserSignInAnswersAChallenge(t *testing.T) {
	b := newBrowser(t, &entra{t: t})
	pages := userSignsIn(t, approves)
	s, _, err := b.SignIn(t.Context(), policy.TokenRequestOptions{
		TenantID: string(fabrikam), Scopes: []string{vaultScope}, Claims: `{"access_token":{"acrs":{"essential":true}}}`,
	}, "ana@contoso.com")
	if err != nil {
		t.Fatal(err)
	}
	if s.Tenant != fabrikam {
		t.Errorf("session is in %s, want %s", s.Tenant, fabrikam)
	}
	page := pages()[0]
	q := page.Query()
	if !strings.Contains(page.Path, string(fabrikam)) || !strings.Contains(q.Get("scope"), vaultScope) ||
		!strings.Contains(q.Get("claims"), "acrs") || q.Get("login_hint") != "ana@contoso.com" {
		t.Errorf("the page does not carry the whole challenge: %s", page)
	}
}

// The window shows these errors, so they have to be readable, and they must not
// hold what Microsoft's libraries put into them: whole responses, tokens
// included.
func TestBrowserSignInFails(t *testing.T) {
	for _, tt := range []struct {
		name   string
		answer func(url.Values) url.Values
		entra  func(*entra)
		want   string
	}{
		{"the user declines", func(page url.Values) url.Values {
			return url.Values{"error": {"access_denied"}, "error_description": {"AADSTS65004: User declined."}, "state": {page.Get("state")}}
		}, func(*entra) {}, "AADSTS65004: User declined."},
		{"another website answers", func(url.Values) url.Values {
			return url.Values{"code": {"attacker-code"}, "state": {"guess"}}
		}, func(*entra) {}, "mismatched"},
		{"Microsoft refuses", approves, func(e *entra) { e.refuse = func(grant) string { return "invalid_grant" } }, "AADSTS50076: more proof needed."},
		{"Microsoft is down", approves, func(e *entra) { e.status = http.StatusServiceUnavailable }, "Microsoft's sign-in service answered Service Unavailable"},
		{"Microsoft answers nonsense", approves, func(e *entra) { e.garble = true }, "json decode error"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := &entra{t: t}
			tt.entra(e)
			b := newBrowser(t, e)
			userSignsIn(t, tt.answer)
			s, _, err := b.SignIn(t.Context(), policy.TokenRequestOptions{}, "")
			if err == nil {
				t.Fatalf("signed in as %+v", s.Account)
			}
			if got := err.Error(); !strings.Contains(got, tt.want) || strings.ContainsAny(got, "{\n") || strings.Contains(got, "Credential") {
				t.Errorf("the user would read %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBrowserSignInCanBeCancelled(t *testing.T) {
	b := newBrowser(t, &entra{t: t})
	pages := userSignsIn(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		for len(pages()) == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
	}()
	if _, _, err := b.SignIn(ctx, policy.TokenRequestOptions{}, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestBrowserResume(t *testing.T) {
	e := &entra{t: t}
	b := newBrowser(t, e)
	pages := userSignsIn(t, approves)
	_, account := signIn(t, b)

	s, err := restart(b).Resume(t.Context(), account, fabrikam)
	if err != nil {
		t.Fatal(err)
	}
	if s.Tenant != fabrikam || s.Account.Name != "ana@contoso.com" {
		t.Errorf("got %+v", s)
	}
	if err := token(t, s, vaultScope); err != nil {
		t.Error(err)
	}
	if n := len(pages()); n != 1 {
		t.Errorf("resuming opened the browser (%d pages)", n)
	}
}

func TestResumeWithoutAUsableAccount(t *testing.T) {
	b := newBrowser(t, &entra{t: t})
	for _, account := range []string{"", "null", "{}", "{nope", `{"version":"9"}`, `{"version":"1.0"}`} {
		var need *SignInRequiredError
		if _, err := b.Resume(t.Context(), json.RawMessage(account), contoso); !errors.As(err, &need) {
			t.Errorf("account %q: got %v, want SignInRequiredError", account, err)
		}
	}
}

// azidentity answers every silent failure with "authentication required". Being
// offline must not look like being signed out.
func TestOutagesAreNotSignedOut(t *testing.T) {
	e := &entra{t: t}
	b := newBrowser(t, e)
	userSignsIn(t, approves)
	s, account := signIn(t, b)

	offline := errors.New("no such host")
	e.set(func() { e.offline = offline })
	var need *SignInRequiredError
	if _, err := restart(b).Resume(t.Context(), account, fabrikam); !errors.Is(err, offline) || errors.As(err, &need) {
		t.Errorf("offline: got %v", err)
	}
	// A stored token that is still valid needs no network.
	if _, err := restart(b).Resume(t.Context(), account, contoso); err != nil {
		t.Errorf("offline with a valid token: %v", err)
	}
	e.set(func() { e.offline, e.status = nil, http.StatusServiceUnavailable })
	if err := token(t, s, vaultScope); err == nil || errors.As(err, &need) {
		t.Errorf("server down: got %v", err)
	}
	e.set(func() { e.status = 0 })
	if err := token(t, s, vaultScope); err != nil {
		t.Errorf("did not recover: %v", err)
	}
}

func TestCancelledIsNotSignedOut(t *testing.T) {
	b := newBrowser(t, &entra{t: t})
	userSignsIn(t, approves)
	s, _ := signIn(t, b)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := s.Credential().GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{vaultScope}})
	var need *SignInRequiredError
	if !errors.Is(err, context.Canceled) || errors.As(err, &need) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestExpiredSignIn(t *testing.T) {
	e := &entra{t: t}
	b := newBrowser(t, e)
	userSignsIn(t, approves)
	s, _ := signIn(t, b)
	e.set(func() {
		e.refuse = func(g grant) string {
			if g.Scope == vaultScope {
				return "interaction_required"
			}
			return ""
		}
	})
	err := token(t, s, vaultScope)
	var need *SignInRequiredError
	if !errors.As(err, &need) {
		t.Fatalf("got %v, want SignInRequiredError", err)
	}
	if need.Request.TenantID != string(contoso) || !slices.Equal(need.Request.Scopes, []string{vaultScope}) {
		t.Errorf("the error lost what Azure asked for: %+v", need.Request)
	}
}

func TestSignOut(t *testing.T) {
	e := &entra{t: t}
	b := newBrowser(t, e)
	userSignsIn(t, approves)
	s, account := signIn(t, b)
	if err := b.SignOut(t.Context()); err != nil {
		t.Fatal(err)
	}

	var need *SignInRequiredError
	if _, err := restart(b).Resume(t.Context(), account, contoso); !errors.As(err, &need) {
		t.Errorf("tokens survived signing out: %v", err)
	}
	e.set(func() { e.grants = nil })
	if err := token(t, s, vaultScope); !errors.As(err, &need) || !strings.Contains(err.Error(), "signed out") {
		t.Errorf("an old session does not know the user signed out: %v", err)
	}
	if need == nil || need.Request.TenantID != string(contoso) || !slices.Equal(need.Request.Scopes, []string{vaultScope}) {
		t.Errorf("the error lost what was asked for: %+v", need)
	}
	if len(e.grants) != 0 {
		t.Errorf("an old session still asks for tokens: %v", e.grants)
	}

	// The same Browser has to work for the next sign-in.
	s, _ = signIn(t, b)
	if err := token(t, s, vaultScope); err != nil {
		t.Error(err)
	}
}

// A refresh that finishes during sign-out writes its tokens to the store. If
// that came after the deletion, they would stay there.
func TestSignOutDuringARefresh(t *testing.T) {
	e := &entra{t: t}
	b := newBrowser(t, e)
	userSignsIn(t, approves)
	s, account := signIn(t, b)

	stalled := make(chan struct{})
	e.set(func() { e.stall = stalled })
	refreshed := make(chan struct{})
	go func() {
		defer close(refreshed)
		_, _ = s.Credential().GetToken(context.Background(), policy.TokenRequestOptions{Scopes: []string{vaultScope}})
	}()
	<-stalled
	start := time.Now()
	if err := b.SignOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("signing out waited %v for a request it should have cancelled", d)
	}
	<-refreshed

	e.set(func() { e.stall = nil })
	var need *SignInRequiredError
	if _, err := restart(b).Resume(t.Context(), account, contoso); !errors.As(err, &need) {
		t.Errorf("a refresh put the tokens back after signing out: %v", err)
	}
}

// askForToken sends what the SDK sends to get a token.
func askForToken(ctx context.Context, c *browserCredential) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://login.microsoftonline.com/organizations/oauth2/v2.0/token", strings.NewReader("grant_type=refresh_token&scope=x"))
	if err != nil {
		return err
	}
	resp, err := observer{c.browser.client}.Do(r)
	if err == nil {
		resp.Body.Close()
	}
	return err
}

func TestSignOutWaitsForWritesInProgress(t *testing.T) {
	b := newBrowser(t, &entra{t: t})
	c, _, err := b.credential(azidentity.AuthenticationRecord{}, "")
	if err != nil {
		t.Fatal(err)
	}
	answered := make(chan struct{})
	var wrote atomic.Bool
	go func() {
		_ = c.use(context.Background(), policy.TokenRequestOptions{}, func(ctx context.Context) error {
			if err := askForToken(ctx, c); err != nil {
				t.Error(err)
			}
			close(answered)
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
				t.Error("signing out did not cancel the request")
			}
			time.Sleep(50 * time.Millisecond) // too late to stop, the write is under way
			wrote.Store(true)
			return nil
		})
	}()
	<-answered
	if err := b.SignOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !wrote.Load() {
		t.Error("deleted the tokens while a request could still write them back")
	}
}

// A sign-in can wait in the browser for minutes. Signing out must not wait for
// it, and it must not bring in tokens when it goes on at last.
func TestSignOutDuringASignIn(t *testing.T) {
	e := &entra{t: t}
	b := newBrowser(t, e)
	c, _, err := b.credential(azidentity.AuthenticationRecord{}, "")
	if err != nil {
		t.Fatal(err)
	}
	_ = c.use(t.Context(), policy.TokenRequestOptions{}, func(ctx context.Context) error {
		done := make(chan error, 1)
		go func() { done <- b.SignOut(context.Background()) }()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("signing out waits for the browser")
		}
		// The cancellation can arrive late, so it must not be the only safeguard.
		if err := askForToken(context.WithoutCancel(ctx), c); err == nil {
			t.Error("asked for a token after signing out")
		}
		return nil
	})
	if len(e.grants) != 0 {
		t.Errorf("got tokens after signing out: %v", e.grants)
	}
}

// On some Linux desktops the program that opens a page ends only when the
// browser does.
func TestBrowserLauncherThatDoesNotReturn(t *testing.T) {
	b := newBrowser(t, &entra{t: t})
	dir := t.TempDir()
	pid := filepath.Join(dir, "pid")
	for _, name := range []string{"open", "xdg-open"} {
		script(t, filepath.Join(dir, name), `echo $$ > '`+pid+`'; exec sleep 30`)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Cleanup(func() {
		raw, _ := os.ReadFile(pid)
		if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
			_ = syscall.Kill(n, syscall.SIGKILL)
		}
	})
	start := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if _, _, err := b.SignIn(ctx, policy.TokenRequestOptions{}, ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want context.DeadlineExceeded", err)
	}
	if err := b.SignOut(t.Context()); err != nil {
		t.Error(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("stuck for %v", d)
	}
}
