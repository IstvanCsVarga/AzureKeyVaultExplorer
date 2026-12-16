// Package app is everything the window can ask for.
//
// The page can call each exported method of Service with any arguments, so all
// of them treat their input as untrusted. Tokens never leave Go, and Reveal is
// the only method that returns a secret.
package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	Notice    string // something the user should know at the start
}

type Service struct {
	o Options

	mu    sync.Mutex
	conn  *connection       // nil while signed out
	asked map[string]signIn // what Azure wants to be asked for, by Problem.SignIn

	copies  atomic.Int64 // how often Copy was called
	copying sync.Mutex   // held while writing to the clipboard
}

// signIn is what a sign-in has to ask for to solve a problem.
type signIn struct {
	request policy.TokenRequestOptions
	tenant  auth.TenantID // where the user wants to be afterwards
}

func New(o Options) *Service { return &Service{o: o, asked: map[string]signIn{}} }

// State is who is signed in, and what went wrong if it should be someone.
type State struct {
	SignedIn bool          `json:"signedIn"`
	Method   auth.Method   `json:"method"`
	Account  string        `json:"account"`
	Tenant   auth.TenantID `json:"tenant"`
	Problem  *Problem      `json:"problem"`
}

// Problem tells the window what went wrong and what can be done about it.
type Problem struct {
	Reason  azure.Reason `json:"reason"`
	Message string       `json:"message"` // in Azure's words
	Address string       `json:"address"` // for Firewall: the user's address as the vault sees it
	Tenant  string       `json:"tenant"`  // for WrongTenant: the one the vault is in
	SignIn  string       `json:"signIn"`  // to solve it by signing in, pass this to Service.SignIn
}

// failure is the only kind of error the window gets. Other errors may hold
// whole responses.
type failure struct{ *Problem }

func (f failure) Error() string { return f.Message }

// fail turns an error of a request made with c, if any, into a failure.
func (s *Service) fail(c *connection, err error) error {
	if err == nil {
		return nil
	}
	return failure{s.explain(c, err, "")}
}

// explain sorts an error. If the user has to sign in, they go to tenant
// afterwards, or back to where they are if it is empty.
func (s *Service) explain(c *connection, err error, tenant auth.TenantID) *Problem {
	if err == nil {
		return nil
	}
	if need := (*auth.SignInRequiredError)(nil); errors.As(err, &need) {
		p := &Problem{Reason: azure.SignIn, Message: need.Err.Error(), SignIn: rand.Text()}
		if c != nil && tenant == "" {
			tenant = c.session.Tenant
			if asked := need.Request.TenantID; asked != "" && !strings.EqualFold(asked, string(tenant)) {
				p.Reason, p.Tenant = azure.WrongTenant, asked
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asked[p.SignIn] = signIn{need.Request, tenant}
		return p
	}
	if errors.Is(err, auth.ErrNoCLI) {
		return &Problem{Reason: azure.NoCLI, Message: err.Error()}
	}
	if other := (*auth.OtherUserError)(nil); errors.As(err, &other) {
		return &Problem{Reason: azure.OtherUser, Message: other.Error()}
	}
	p := azure.Explain(err)
	return &Problem{Reason: p.Reason, Message: p.Message, Address: p.Address}
}

func (s *Service) current() (*connection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return nil, failure{&Problem{Reason: azure.SignIn, Message: "nobody is signed in"}}
	}
	return s.conn, nil
}

func (s *Service) state(p *Problem) State {
	c, err := s.current()
	if err != nil {
		return State{Problem: p}
	}
	now := c.session
	return State{SignedIn: true, Method: now.Method, Account: now.Account.Name, Tenant: now.Tenant, Problem: p}
}

// connect makes session the current one and remembers how to get back to it.
func (s *Service) connect(session *auth.Session, account json.RawMessage) (*connection, error) {
	c := newConnection(session, s.o.HTTP)
	s.mu.Lock()
	s.conn = c
	clear(s.asked)
	s.mu.Unlock()
	return c, s.o.Store.Update(func(v *store.Settings) {
		v.SignIn, v.TenantID, v.Account = string(session.Method), string(session.Tenant), account
	})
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
		return s.state(s.explain(nil, err, tenant))
	}
	c, err := s.connect(session, saved.Account)
	return s.state(s.explain(c, err, ""))
}

// SignIn opens the browser and waits for the user. To solve a problem, pass its
// SignIn. Anything else starts afresh, in the account's own tenant.
func (s *Service) SignIn(ctx context.Context, problem string) (State, error) {
	var saved struct {
		Username string `json:"username"`
	}
	_ = json.Unmarshal(s.o.Store.Get().Account, &saved) // there may be none
	hint := saved.Username
	if c, err := s.current(); err == nil {
		hint = c.session.Account.Name
	}
	s.mu.Lock()
	want := s.asked[problem]
	s.mu.Unlock()

	session, account, err := s.o.Auth.SignIn(ctx, want.request, hint)
	if err != nil {
		return State{}, s.fail(nil, err)
	}
	var back error
	if want.tenant != "" && session.Tenant != want.tenant {
		var there *auth.Session
		if there, back = session.Switch(ctx, want.tenant); back == nil {
			session = there
		}
	}
	if ctx.Err() != nil {
		return State{}, s.fail(nil, ctx.Err()) // the window has given up on this
	}
	c, err := s.connect(session, account)
	if back != nil {
		return s.state(s.explain(c, back, want.tenant)), nil
	}
	return s.state(s.explain(c, err, "")), nil
}

// UseCLI signs in with the Azure CLI's session, in the CLI's own tenant.
func (s *Service) UseCLI(ctx context.Context) (State, error) {
	session, err := s.o.Auth.FromCLI(ctx, "")
	if err != nil {
		return State{}, s.fail(nil, err)
	}
	// Don't leave tokens behind that are no longer used.
	left := s.o.Auth.SignOut(ctx)
	c, err := s.connect(session, nil)
	return s.state(s.explain(c, errors.Join(left, err), "")), nil
}

// SignOut forgets the session and deletes its tokens. The Azure CLI's own
// session is left alone.
func (s *Service) SignOut(ctx context.Context) State {
	s.mu.Lock()
	s.conn = nil
	clear(s.asked)
	s.mu.Unlock()
	err := errors.Join(s.o.Auth.SignOut(ctx), s.o.Store.Update(func(v *store.Settings) {
		v.SignIn, v.TenantID, v.Account = store.SignedOut, "", nil
	}))
	return s.state(s.explain(nil, err, ""))
}

// Tenants lists the tenants the user can switch to.
func (s *Service) Tenants(ctx context.Context) ([]auth.Tenant, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	tenants, err := c.azure.Tenants(ctx)
	return tenants, s.fail(c, err)
}

func (s *Service) SwitchTenant(ctx context.Context, id string) (State, error) {
	c, err := s.current()
	if err != nil {
		return State{}, err
	}
	tenant, err := auth.ParseTenantID(id)
	if err != nil {
		return State{}, s.fail(c, err)
	}
	session, err := c.session.Switch(ctx, tenant)
	if err != nil {
		return State{}, failure{s.explain(c, err, tenant)}
	}
	c, err = s.connect(session, s.o.Store.Get().Account)
	return s.state(s.explain(c, err, "")), nil
}

// Settings is what the window needs before anyone has signed in.
type Settings struct {
	Theme            string   `json:"theme"`
	ClipboardSeconds int      `json:"clipboardSeconds"`
	Pins             []string `json:"pins"`
	Version          string   `json:"version"`
	Demo             bool     `json:"demo"`
	Notice           string   `json:"notice"`
}

func (s *Service) Settings() Settings {
	v := s.o.Store.Get()
	return Settings{v.Theme, v.ClipboardSeconds, v.Pins, s.o.Version, s.o.Demo, s.o.Notice}
}

func (s *Service) SetTheme(theme string) error {
	if !slices.Contains(store.Themes, theme) {
		return s.fail(nil, fmt.Errorf("there is no theme %q", theme))
	}
	return s.fail(nil, s.o.Store.Update(func(v *store.Settings) { v.Theme = theme }))
}

// SetClipboardSeconds sets how long a copied secret stays. 0 means forever.
func (s *Service) SetClipboardSeconds(seconds int) error {
	if seconds < 0 || seconds > store.MaxClipboardSeconds {
		return s.fail(nil, fmt.Errorf("choose between 0 and %d seconds", store.MaxClipboardSeconds))
	}
	return s.fail(nil, s.o.Store.Update(func(v *store.Settings) { v.ClipboardSeconds = seconds }))
}

func (s *Service) SetPinned(vault string, pinned bool) error {
	if pinned {
		if err := azure.CheckVault(vault); err != nil {
			return s.fail(nil, err)
		}
	}
	return s.fail(nil, s.o.Store.SetPinned(vault, pinned))
}

// Vaults lists the vaults that Azure shows the user in this tenant.
func (s *Service) Vaults(ctx context.Context) ([]azure.Vault, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	vaults, err := c.listVaults(ctx)
	return vaults, s.fail(c, err)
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
	return page, s.fail(c, err)
}

// FindItems returns the items that match, written as kind/name. It searches
// everything that Items has returned for the vault so far.
func (s *Service) FindItems(vault, query string, o search.Options) ([]string, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	found, err := c.findItems(vault, query, o)
	return found, s.fail(c, err)
}

// Versions lists an item's versions, newest first.
func (s *Service) Versions(ctx context.Context, vault string, kind azure.Kind, name string) ([]azure.Item, error) {
	c, err := s.current()
	if err != nil {
		return nil, err
	}
	versions, err := c.azure.Versions(ctx, vault, kind, name)
	return versions, s.fail(c, err)
}

// Reveal returns a secret for the window to show. An empty version means the
// current one.
func (s *Service) Reveal(ctx context.Context, vault, name, version string) (string, error) {
	c, err := s.current()
	if err != nil {
		return "", err
	}
	value, err := c.azure.SecretValue(ctx, vault, name, version)
	return value.Reveal(), s.fail(c, err)
}

// Copy puts a secret on the clipboard without showing it to the window, or only
// a part of it if that is not empty. It returns after how many seconds the
// clipboard will be cleared, or 0 for never.
func (s *Service) Copy(ctx context.Context, vault, name, version, part string) (int, error) {
	c, err := s.current()
	if err != nil {
		return 0, err
	}
	this := s.copies.Add(1)
	value, err := c.azure.SecretValue(ctx, vault, name, version)
	if err != nil {
		return 0, s.fail(c, err)
	}
	text := value.Reveal()
	if part != "" {
		if !strings.Contains(text, part) { // or the page could have anything pasted
			return 0, s.fail(c, errors.New("the secret does not contain what you have selected"))
		}
		text = part
	}
	s.copying.Lock()
	defer s.copying.Unlock()
	if this != s.copies.Load() {
		return 0, s.fail(c, errors.New("you have copied something else since")) // and that was faster
	}
	seconds := s.o.Store.Get().ClipboardSeconds
	return seconds, s.fail(c, s.o.Clipboard.Copy(text, time.Duration(seconds)*time.Second))
}

// ClearClipboard removes a copied secret right away.
func (s *Service) ClearClipboard() error { return s.fail(nil, s.o.Clipboard.Flush()) }

func (s *Service) KeyDetails(ctx context.Context, vault, name, version string) (azure.KeyInfo, error) {
	c, err := s.current()
	if err != nil {
		return azure.KeyInfo{}, err
	}
	info, err := c.azure.KeyDetails(ctx, vault, name, version)
	return info, s.fail(c, err)
}

func (s *Service) CertificateDetails(ctx context.Context, vault, name, version string) (azure.CertificateInfo, error) {
	c, err := s.current()
	if err != nil {
		return azure.CertificateInfo{}, err
	}
	info, err := c.azure.CertificateDetails(ctx, vault, name, version)
	return info, s.fail(c, err)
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
		return s.fail(c, err)
	}
	return s.fail(c, s.o.OpenURL(link))
}
