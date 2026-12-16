// Package app is everything the window can ask for.
//
// The page can call each exported method of Service with any arguments, so all
// of them treat their input as untrusted. Tokens never leave Go, and Reveal is
// the only method that returns a secret.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"

	"github.com/IstvanCsVarga/strongroom/internal/auth"
	"github.com/IstvanCsVarga/strongroom/internal/azure"
	"github.com/IstvanCsVarga/strongroom/internal/clipboard"
	"github.com/IstvanCsVarga/strongroom/internal/search"
	"github.com/IstvanCsVarga/strongroom/internal/store"
)

// Auth signs the user in. Package auth does it for real.
type Auth interface {
	FromCLI(ctx context.Context, tenant auth.TenantID) (*auth.Session, error)
	Resume(ctx context.Context, account json.RawMessage, tenant auth.TenantID) (*auth.Session, error)
	// SignIn is the only method that may open a browser.
	SignIn(ctx context.Context, request policy.TokenRequestOptions, hint string) (*auth.Session, json.RawMessage, error)
	SignOut(ctx context.Context) error
}

type Options struct {
	Auth      Auth
	HTTP      *http.Client
	Store     *store.Store
	Clipboard *clipboard.Clipboard
	OpenURL   func(string) error // shows a web page in the user's browser
	Version   string
	Demo      bool
}

type Service struct {
	o Options

	mu   sync.Mutex
	conn *connection // nil while signed out
	want signIn
}

// signIn is what Azure asked for last, to be answered at the next sign-in.
type signIn struct {
	request policy.TokenRequestOptions
	tenant  auth.TenantID // where the user wants to be afterwards
}

func New(o Options) *Service { return &Service{o: o} }

// State is who is signed in, and what went wrong if it should be someone.
type State struct {
	SignedIn bool           `json:"signedIn"`
	Method   auth.Method    `json:"method"`
	Account  string         `json:"account"`
	Tenant   auth.TenantID  `json:"tenant"`
	Problem  *azure.Problem `json:"problem"`
}

// failure is the only kind of error the window gets. Other errors may hold
// whole responses.
type failure struct{ *azure.Problem }

func (f failure) Error() string { return f.Message }

func (s *Service) fail(err error) error {
	if err == nil {
		return nil
	}
	return failure{s.explain(err, "")}
}

// explain sorts an error. If Azure wants the user to sign in, the next sign-in
// will ask for just that and then go to tenant, or stay in the current one.
func (s *Service) explain(err error, tenant auth.TenantID) *azure.Problem {
	if need := (*auth.SignInRequiredError)(nil); errors.As(err, &need) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if tenant == "" && s.conn != nil {
			tenant = s.conn.session.Tenant
		}
		s.want = signIn{need.Request, tenant}
		return &azure.Problem{Reason: azure.SignIn, Message: need.Err.Error()}
	}
	if errors.Is(err, auth.ErrNoCLI) {
		return &azure.Problem{Reason: azure.NoCLI, Message: err.Error()}
	}
	return azure.Explain(err)
}

func (s *Service) current() (*connection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return nil, failure{&azure.Problem{Reason: azure.SignIn, Message: "nobody is signed in"}}
	}
	return s.conn, nil
}

func (s *Service) state(p *azure.Problem) State {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return State{Problem: p}
	}
	now := s.conn.session
	return State{SignedIn: true, Method: now.Method, Account: now.Account.Name, Tenant: now.Tenant, Problem: p}
}

// connect makes session the current one and remembers how to get back to it.
func (s *Service) connect(session *auth.Session, account json.RawMessage) State {
	s.mu.Lock()
	s.conn = newConnection(session, s.o.HTTP)
	s.want = signIn{}
	s.mu.Unlock()
	err := s.o.Store.Update(func(v *store.Settings) {
		v.SignIn, v.TenantID, v.Account = string(session.Method), string(session.Tenant), account
	})
	return s.state(s.explain(err, ""))
}

// Start picks up the last session without asking the user anything.
func (s *Service) Start(ctx context.Context) State {
	saved := s.o.Store.Get()
	tenant, _ := auth.ParseTenantID(saved.TenantID) // or the account's own
	var session *auth.Session
	var err error
	switch saved.SignIn {
	case store.SignedOut:
		return s.state(nil)
	case string(auth.MethodBrowser):
		session, err = s.o.Auth.Resume(ctx, saved.Account, tenant)
	default:
		session, err = s.o.Auth.FromCLI(ctx, tenant)
		if err != nil && saved.SignIn == "" {
			return s.state(nil) // it was worth a try
		}
	}
	if err != nil {
		return s.state(s.explain(err, tenant))
	}
	return s.connect(session, saved.Account)
}

// SignIn opens the browser and waits for the user.
func (s *Service) SignIn(ctx context.Context) (State, error) {
	s.mu.Lock()
	want := s.want
	var saved struct {
		Username string `json:"username"`
	}
	_ = json.Unmarshal(s.o.Store.Get().Account, &saved) // there may be none
	hint := saved.Username
	if s.conn != nil {
		hint = s.conn.session.Account.Name
	}
	s.mu.Unlock()

	session, account, err := s.o.Auth.SignIn(ctx, want.request, hint)
	if err != nil {
		if ctx.Err() == nil {
			// The same request may fail every time, for example in a tenant the
			// user was removed from. Start afresh at the next try.
			s.mu.Lock()
			s.want = signIn{}
			s.mu.Unlock()
		}
		return State{}, s.fail(err)
	}
	var back error
	if want.tenant != "" && session.Tenant != want.tenant {
		var there *auth.Session
		if there, back = session.Switch(ctx, want.tenant); back == nil {
			session = there
		}
	}
	state := s.connect(session, account)
	if back != nil {
		state.Problem = s.explain(back, want.tenant)
	}
	return state, nil
}

// UseCLI signs in with the Azure CLI's session, in the CLI's own tenant.
func (s *Service) UseCLI(ctx context.Context) (State, error) {
	session, err := s.o.Auth.FromCLI(ctx, "")
	if err != nil {
		return State{}, s.fail(err)
	}
	// Don't leave tokens behind that are no longer used.
	err = s.o.Auth.SignOut(ctx)
	state := s.connect(session, nil)
	if err != nil {
		state.Problem = s.explain(err, "")
	}
	return state, nil
}

// SignOut forgets the session and deletes its tokens. The Azure CLI's own
// session is left alone.
func (s *Service) SignOut(ctx context.Context) State {
	s.mu.Lock()
	s.conn, s.want = nil, signIn{}
	s.mu.Unlock()
	err := errors.Join(s.o.Auth.SignOut(ctx), s.o.Store.Update(func(v *store.Settings) {
		v.SignIn, v.TenantID, v.Account = store.SignedOut, "", nil
	}))
	return s.state(s.explain(err, ""))
}

// Tenants lists the tenants the user can switch to.
func (s *Service) Tenants(ctx context.Context) ([]auth.Tenant, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	tenants, err := c.azure.Tenants(ctx)
	return tenants, s.fail(err)
}

func (s *Service) SwitchTenant(ctx context.Context, id string) (State, error) {
	c, err := s.current()
	if err != nil {
		return State{}, err
	}
	tenant, err := auth.ParseTenantID(id)
	if err != nil {
		return State{}, s.fail(err)
	}
	session, err := c.session.Switch(ctx, tenant)
	if err != nil {
		return State{}, failure{s.explain(err, tenant)}
	}
	return s.connect(session, s.o.Store.Get().Account), nil
}

// Settings is what the window needs before anyone has signed in.
type Settings struct {
	Theme            string   `json:"theme"`
	ClipboardSeconds int      `json:"clipboardSeconds"`
	Pins             []string `json:"pins"`
	Version          string   `json:"version"`
	Demo             bool     `json:"demo"`
}

func (s *Service) Settings() Settings {
	v := s.o.Store.Get()
	return Settings{v.Theme, v.ClipboardSeconds, v.Pins, s.o.Version, s.o.Demo}
}

func (s *Service) SetTheme(theme string) error {
	if !slices.Contains(store.Themes, theme) {
		return s.fail(fmt.Errorf("there is no theme %q", theme))
	}
	return s.fail(s.o.Store.Update(func(v *store.Settings) { v.Theme = theme }))
}

// SetClipboardSeconds sets how long a copied secret stays. 0 means forever.
func (s *Service) SetClipboardSeconds(seconds int) error {
	if seconds < 0 || seconds > store.MaxClipboardSeconds {
		return s.fail(fmt.Errorf("choose between 0 and %d seconds", store.MaxClipboardSeconds))
	}
	return s.fail(s.o.Store.Update(func(v *store.Settings) { v.ClipboardSeconds = seconds }))
}

func (s *Service) SetPinned(vault string, pinned bool) error {
	if pinned {
		if err := azure.CheckVault(vault); err != nil {
			return s.fail(err)
		}
	}
	return s.fail(s.o.Store.SetPinned(vault, pinned))
}

// Vaults lists the vaults that Azure shows the user in this tenant.
func (s *Service) Vaults(ctx context.Context) ([]azure.Vault, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	vaults, err := c.listVaults(ctx)
	return vaults, s.fail(err)
}

// FindVaults returns the names of the listed vaults that match.
func (s *Service) FindVaults(query string) []string {
	c, err := s.current()
	if err != nil {
		return []string{}
	}
	return c.findVaults(query)
}

// Items returns a page of a vault's secrets, keys or certificates: the first
// one if next is empty, else the one that Page.Next stands for. The vault can
// be any the user knows the name of.
func (s *Service) Items(ctx context.Context, vault string, kind azure.Kind, next string) (Page, error) {
	c, err := s.current()
	if err != nil {
		return Page{}, err
	}
	page, err := c.items(ctx, vault, kind, next)
	return page, s.fail(err)
}

// FindItems returns the items that match, written as kind/name. It searches
// everything that Items has returned for the vault so far.
func (s *Service) FindItems(vault, query string, o search.Options) ([]string, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	found, err := c.findItems(vault, query, o)
	return found, s.fail(err)
}

// Versions lists an item's versions, newest first.
func (s *Service) Versions(ctx context.Context, vault string, kind azure.Kind, name string) ([]azure.Item, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	versions, err := c.azure.Versions(ctx, vault, kind, name)
	return versions, s.fail(err)
}

// Reveal returns a secret for the window to show. An empty version means the
// current one.
func (s *Service) Reveal(ctx context.Context, vault, name, version string) (string, error) {
	c, err := s.current()
	if err != nil {
		return "", err
	}
	value, err := c.azure.SecretValue(ctx, vault, name, version)
	return value.Reveal(), s.fail(err)
}

// Copy puts a secret on the clipboard without showing it to the window. It
// returns after how many seconds the clipboard will be cleared, or 0 for never.
func (s *Service) Copy(ctx context.Context, vault, name, version string) (int, error) {
	c, err := s.current()
	if err != nil {
		return 0, err
	}
	value, err := c.azure.SecretValue(ctx, vault, name, version)
	if err != nil {
		return 0, s.fail(err)
	}
	seconds := s.o.Store.Get().ClipboardSeconds
	return seconds, s.fail(s.o.Clipboard.Copy(value.Reveal(), time.Duration(seconds)*time.Second))
}

// ClearClipboard removes a copied secret right away.
func (s *Service) ClearClipboard() { s.o.Clipboard.Flush() }

func (s *Service) KeyDetails(ctx context.Context, vault, name, version string) (azure.KeyInfo, error) {
	c, err := s.current()
	if err != nil {
		return azure.KeyInfo{}, err
	}
	info, err := c.azure.KeyDetails(ctx, vault, name, version)
	return info, s.fail(err)
}

func (s *Service) CertificateDetails(ctx context.Context, vault, name, version string) (azure.CertificateInfo, error) {
	c, err := s.current()
	if err != nil {
		return azure.CertificateInfo{}, err
	}
	info, err := c.azure.CertificateDetails(ctx, vault, name, version)
	return info, s.fail(err)
}

// OpenPortal shows an item in the Azure portal, or a listed vault if kind is
// empty.
func (s *Service) OpenPortal(vault string, kind azure.Kind, name string) error {
	c, err := s.current()
	if err != nil {
		return err
	}
	link, err := c.portalLink(vault, kind, name)
	if err != nil {
		return s.fail(err)
	}
	return s.fail(s.o.OpenURL(link))
}
