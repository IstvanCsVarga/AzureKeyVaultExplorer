package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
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

	// writing is held for reading by everything that may store tokens, and for
	// writing while they are deleted.
	writing sync.RWMutex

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
func (b *Browser) SignIn(ctx context.Context, request policy.TokenRequestOptions, hint string) (*Session, json.RawMessage, error) {
	c, stored, err := b.credential(azidentity.AuthenticationRecord{}, hint)
	if err != nil {
		return nil, nil, err
	}
	if len(request.Scopes) == 0 {
		request.Scopes = []string{armScope}
	}
	request.EnableCAE = true

	waiting, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()
	var record azidentity.AuthenticationRecord
	err = c.use(waiting, func(ctx context.Context) (err error) {
		record, err = c.azure.Authenticate(ctx, &request)
		return err
	})
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if waiting.Err() != nil {
		return nil, nil, fmt.Errorf("nobody signed in within %v", signInTimeout)
	}
	if err != nil {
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

// Resume opens a session with an account from an earlier SignIn. It never
// opens the browser.
func (b *Browser) Resume(ctx context.Context, account json.RawMessage, tenant TenantID) (*Session, error) {
	var record azidentity.AuthenticationRecord
	if err := json.Unmarshal(account, &record); err != nil || record.HomeAccountID == "" {
		return nil, &SignInRequiredError{policy.TokenRequestOptions{TenantID: string(tenant)}, errors.New("no saved sign-in")}
	}
	c, _, err := b.credential(record, "")
	if err != nil {
		return nil, err
	}
	return Open(ctx, MethodBrowser, c, tenant)
}

// SignOut deletes the stored tokens of every browser sign-in and ends their
// sessions. Token requests in progress are cancelled and waited for first: one
// that finished later would put its tokens back.
func (b *Browser) SignOut(ctx context.Context) error {
	b.mu.Lock()
	end := b.signOut
	b.signedIn, b.signOut = context.WithCancel(context.Background())
	b.mu.Unlock()
	end()

	b.writing.Lock()
	defer b.writing.Unlock()
	return deleteTokens(ctx, b.store)
}

// credential reports whether the tokens it gets will be stored.
func (b *Browser) credential(record azidentity.AuthenticationRecord, hint string) (*browserCredential, bool, error) {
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
		DisableAutomaticAuthentication: true,
		LoginHint:                      hint,
	})
	if err != nil {
		return nil, false, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return &browserCredential{azure, b, b.signedIn}, storeErr == nil, nil
}

type browserCredential struct {
	azure    *azidentity.InteractiveBrowserCredential
	browser  *Browser
	signedIn context.Context
}

func (c *browserCredential) GetToken(ctx context.Context, o policy.TokenRequestOptions) (azcore.AccessToken, error) {
	var last outcome
	var tk azcore.AccessToken
	err := c.use(context.WithValue(ctx, outcomeKey{}, &last), func(ctx context.Context) (err error) {
		tk, err = c.azure.GetToken(ctx, o)
		return err
	})
	var required *azidentity.AuthenticationRequiredError
	if errors.As(err, &required) {
		if last.err != nil {
			return tk, last.err
		}
		return tk, &SignInRequiredError{o, errors.New("your sign-in has expired, or Azure wants to check that it is still you")}
	}
	return tk, err
}

// use runs op, which may store tokens, unless the user has signed out.
func (c *browserCredential) use(ctx context.Context, op func(context.Context) error) error {
	c.browser.writing.RLock()
	defer c.browser.writing.RUnlock()
	if c.signedIn.Err() != nil {
		return &SignInRequiredError{Err: errors.New("you signed out")}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(c.signedIn, cancel)()
	return op(ctx)
}

// observer notes how the last HTTP request of a token request went. azidentity
// reports every silent failure as "authentication required", so without this
// being offline would look like being signed out.
type observer struct{ client *http.Client }

type outcome struct{ err error }
type outcomeKey struct{}

func (o observer) Do(r *http.Request) (*http.Response, error) {
	resp, err := o.client.Do(r)
	if last, ok := r.Context().Value(outcomeKey{}).(*outcome); ok {
		last.err = err
		if err == nil && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) {
			last.err = fmt.Errorf("Microsoft's sign-in service answered %s", resp.Status)
		}
	}
	return resp, err
}
