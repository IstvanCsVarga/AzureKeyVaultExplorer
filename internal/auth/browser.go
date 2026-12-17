package auth

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity/cache"
)

// signInTimeout ends a sign-in whose browser tab was closed or forgotten.
const signInTimeout = 5 * time.Minute

// Browser signs users in through their web browser. It keeps the tokens in the
// operating system's protected store, or in memory if there is none.
type Browser struct {
	store  string
	client *http.Client

	// storing is held for reading while tokens may come in and be stored, and
	// for writing while they are deleted.
	storing sync.RWMutex

	mu       sync.Mutex
	signedIn context.Context // over once the user signs out
	signOut  context.CancelFunc
}

func NewBrowser(client *http.Client) *Browser { return newBrowserWith("strongroom", client) }

func newBrowserWith(store string, client *http.Client) *Browser {
	b := &Browser{store: store, client: client}
	b.signedIn, b.signOut = context.WithCancel(context.Background())
	return b
}

// SignIn opens the browser and waits for the user. The zero request asks for
// the user's own tenant; to answer a SignInRequiredError, pass its Request.
//
// It also returns the account to give to Resume after a restart. The account
// holds no tokens, and is nil if this system has nowhere safe to keep them.
func (b *Browser) SignIn(ctx context.Context, app App, request policy.TokenRequestOptions, hint string) (*Session, json.RawMessage, error) {
	b.discardForeign()
	c, stored, err := b.credential(app, azidentity.AuthenticationRecord{}, hint)
	if err != nil {
		return nil, nil, err
	}
	if len(request.Scopes) == 0 {
		request.Scopes = []string{armScope}
	}
	request.EnableCAE = true

	waiting, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()
	defer context.AfterFunc(c.signedIn, cancel)()
	var record azidentity.AuthenticationRecord
	done := make(chan error, 1)
	go func() {
		done <- c.use(waiting, request, func(ctx context.Context) (err error) {
			record, err = c.azure.Authenticate(ctx, &request)
			return err
		})
	}()
	select {
	case err = <-done:
	case <-waiting.Done():
		// Authenticate can be stuck: it does not return before every request to
		// its port has ended, and any program can send one.
		err = waiting.Err()
	}
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return nil, nil, ctx.Err()
	case c.signedIn.Err() != nil:
		return nil, nil, errors.New("you signed out")
	case waiting.Err() != nil:
		return nil, nil, fmt.Errorf("nobody signed in within %v", signInTimeout)
	default:
		return nil, nil, err
	}

	tenant := request.TenantID
	if tenant == "" {
		tenant = record.TenantID
	}
	id, err := ParseTenantID(tenant)
	if err != nil {
		return nil, nil, err
	}
	s, err := Open(ctx, MethodBrowser, c, id)
	if err != nil || !stored {
		return s, nil, err
	}
	account, err := json.Marshal(record)
	return s, account, err
}

// Resume opens a session with an account from an earlier SignIn as the same app.
// It never opens the browser.
func (b *Browser) Resume(ctx context.Context, app App, account json.RawMessage, tenant TenantID) (*Session, error) {
	var record azidentity.AuthenticationRecord
	request := policy.TokenRequestOptions{TenantID: string(tenant)}
	if err := json.Unmarshal(account, &record); err != nil || record.HomeAccountID == "" {
		return nil, &SignInRequiredError{request, errors.New("no saved sign-in")}
	}
	if b.discardForeign() {
		return nil, &SignInRequiredError{request, errors.New("your sign-in was saved by another version of Strongroom, and macOS only hands it over for your password")}
	}
	c, _, err := b.credential(app, record, "")
	if err != nil {
		return nil, err
	}
	return Open(ctx, MethodBrowser, c, tenant)
}

// SignOut deletes the stored tokens of every browser sign-in and ends their
// sessions. Token requests in progress are cancelled and waited for first,
// because one that finished later would put its tokens back.
func (b *Browser) SignOut(context.Context) error {
	b.mu.Lock()
	end := b.signOut
	b.signedIn, b.signOut = context.WithCancel(context.Background())
	b.mu.Unlock()
	end()

	b.storing.Lock()
	defer b.storing.Unlock()
	return deleteTokens(b.store)
}

// discard deletes stored tokens that cannot be read, such as a file that was cut
// short when the disk was full. Microsoft's library would fail at it in every
// sign-in, and delete nothing.
func (b *Browser) discard() {
	b.storing.Lock()
	defer b.storing.Unlock()
	_ = deleteTokens(b.store)
}

// discardForeign does that with what another version of the app has stored, and
// reports whether there was something.
func (b *Browser) discardForeign() bool {
	foreign := areForeign(b.store)
	if foreign {
		b.discard()
	}
	return foreign
}

// credential reports whether the tokens it gets will be stored.
func (b *Browser) credential(app App, record azidentity.AuthenticationRecord, hint string) (*browserCredential, bool, error) {
	store, storeErr := cache.New(&cache.Options{Name: b.store})
	azure, err := azidentity.NewInteractiveBrowserCredential(&azidentity.InteractiveBrowserCredentialOptions{
		// Naming the cloud keeps AZURE_AUTHORITY_HOST from choosing the login page.
		ClientOptions: policy.ClientOptions{
			Cloud:     cloud.AzurePublic,
			Transport: observer{b.client},
			Retry:     policy.RetryOptions{MaxRetries: 2, RetryDelay: 500 * time.Millisecond, MaxRetryDelay: 5 * time.Second},
		},
		AdditionallyAllowedTenants:     []string{"*"},
		AuthenticationRecord:           record,
		Cache:                          store,
		ClientID:                       app.ID,
		TenantID:                       string(app.Tenant),
		DisableAutomaticAuthentication: true,
		LoginHint:                      hint,
	})
	if err != nil {
		return nil, false, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return &browserCredential{azure, app, b, b.signedIn}, storeErr == nil, nil
}

type browserCredential struct {
	azure    *azidentity.InteractiveBrowserCredential
	app      App
	browser  *Browser
	signedIn context.Context
}

func (c *browserCredential) GetToken(ctx context.Context, o policy.TokenRequestOptions) (azcore.AccessToken, error) {
	var tk azcore.AccessToken
	err := c.use(ctx, o, func(ctx context.Context) (err error) {
		tk, err = c.azure.GetToken(ctx, o)
		return err
	})
	return tk, err
}

// use runs op, which gets tokens for request, unless the user has signed out.
// It sorts out what went wrong, because azidentity reports every silent failure
// as "authentication required", also being offline.
func (c *browserCredential) use(ctx context.Context, request policy.TokenRequestOptions, op func(context.Context) error) error {
	signedOut := &SignInRequiredError{request, errors.New("you signed out")}
	if c.signedIn.Err() != nil {
		return signedOut
	}
	if home, asked := string(c.app.Tenant), request.TenantID; home != "" && asked != "" && !strings.EqualFold(asked, home) {
		return errors.New("your company's app only signs in to the tenant that it is registered in")
	}
	running, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(c.signedIn, cancel)()
	state := operation{credential: c, cancel: cancel}
	err := state.run(running, op)
	var required *azidentity.AuthenticationRequiredError
	silent := errors.As(err, &required)
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case c.signedIn.Err() != nil:
		return signedOut
	case state.failed != nil:
		return state.failed
	case state.refused && silent:
		return &SignInRequiredError{request, errors.New("your sign-in has expired, or Azure wants to check that it is still you")}
	case state.refused:
		return readable(err)
	case state.storing && silent:
		c.browser.discard()
		return &SignInRequiredError{request, errors.New("your sign-in could not be saved on this computer, its disk may be full")}
	case state.storing:
		c.browser.discard()
		return fmt.Errorf("the sign-in could not be saved on this computer: %w", readable(err))
	case silent: // Azure was not even asked
		c.browser.discard()
		return &SignInRequiredError{request, errors.New("there is no saved sign-in")}
	case strings.Contains(err.Error(), "could not open the browser"):
		return errors.New("could not open the browser")
	}
	// Any website can send an answer to the port that waits for the browser, so
	// don't repeat what it says.
	return errors.New("the sign-in was not finished in the browser")
}

// readable drops what Microsoft's libraries put into an error: whole responses,
// which can hold tokens.
func readable(err error) error {
	var failed *azidentity.AuthenticationFailedError
	if errors.As(err, &failed) && failed.RawResponse != nil {
		var body struct {
			Description string `json:"error_description"`
		}
		if raw, err := runtime.Payload(failed.RawResponse); err == nil && json.Unmarshal(raw, &body) == nil && body.Description != "" {
			return errors.New(body.Description)
		}
		return fmt.Errorf("Microsoft's sign-in service answered %s", failed.RawResponse.Status)
	}
	first, _, _ := strings.Cut(err.Error(), "\n")
	return errors.New(strings.TrimPrefix(first, "InteractiveBrowserCredential: "))
}

// storeTimeout is for writing down new tokens. It is long, because macOS may
// ask the user first.
var storeTimeout = time.Minute

// operation is a sign-in or token request in progress.
type operation struct {
	credential *browserCredential
	cancel     context.CancelFunc
	storing    bool // asked for tokens, and holds Browser.storing
	// What became of the last HTTP request: it failed, or Azure said no, or
	// neither.
	failed  error
	refused bool
}

func (op *operation) run(ctx context.Context, do func(context.Context) error) error {
	defer func() {
		if op.storing {
			op.credential.browser.storing.RUnlock()
		}
	}()
	return do(context.WithValue(ctx, operationKey{}, op))
}

type operationKey struct{}

// observer sees every HTTP request of an operation.
type observer struct{ client *http.Client }

func (o observer) Do(r *http.Request) (*http.Response, error) {
	op := r.Context().Value(operationKey{}).(*operation)
	// Tokens only come in as the answer to a POST, and are stored right after.
	wantsToken := r.Method == http.MethodPost
	if wantsToken && !op.storing {
		op.credential.browser.storing.RLock()
		op.storing = true
	}
	if err := cmp.Or(op.credential.signedIn.Err(), r.Context().Err()); err != nil {
		return nil, err
	}
	resp, err := o.client.Do(r)
	var body []byte
	if err == nil {
		body, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
	}
	op.failed, op.refused = err, false
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))

	var answer struct {
		Error string `json:"error"`
		Token string `json:"access_token"`
	}
	err = json.Unmarshal(body, &answer)
	switch status := resp.StatusCode; {
	case err == nil && status < 300 && !wantsToken:
	case err == nil && status < 300 && answer.Token != "":
		// All that is left is to store it. Microsoft's library would try that
		// for as long as it may if what is stored already is damaged.
		time.AfterFunc(storeTimeout, op.cancel)
	case err == nil && answer.Error != "" && answer.Error != "temporarily_unavailable" && status < 500 && status != http.StatusTooManyRequests:
		op.refused = true
	default:
		op.failed = fmt.Errorf("Microsoft's sign-in service gave no usable answer (%s)", resp.Status)
	}
	return resp, nil
}
