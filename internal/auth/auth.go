// Package auth signs the user in to Azure, either with the session of an
// installed Azure CLI or through the browser.
package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

// armScope has to be spelled the way the SDK's clients spell it, or cached
// tokens would not be found.
var armScope = cloud.AzurePublic.Services[cloud.ResourceManager].Audience + "/.default"

// TenantID is a Microsoft Entra tenant's GUID in lower case.
type TenantID string

var guid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func ParseTenantID(s string) (TenantID, error) {
	id := strings.ToLower(s)
	if !guid.MatchString(id) {
		return "", fmt.Errorf("%q is not a tenant ID", s)
	}
	return TenantID(id), nil
}

// App is what the browser sign-in introduces itself as: an app that the user's
// company has registered with Microsoft, or the Azure CLI if it is empty.
type App struct {
	ID     string
	Tenant TenantID // where it is registered
}

func ParseApp(id, tenant string) (App, error) {
	if id == "" && tenant == "" {
		return App{}, nil
	}
	id = strings.ToLower(id)
	if !guid.MatchString(id) {
		return App{}, fmt.Errorf("%q is not an application ID", id)
	}
	in, err := ParseTenantID(tenant)
	if err != nil {
		return App{}, err
	}
	return App{id, in}, nil
}

// Method is how the user signed in.
type Method string

const (
	MethodCLI     Method = "cli"
	MethodBrowser Method = "browser"
)

// Account is who Azure says the user is in one tenant. The same person has a
// different object ID in every tenant.
type Account struct {
	Name     string
	ObjectID string
	IsApp    bool // a service principal or managed identity
}

// Session is a signed-in user in one tenant. It never changes: switching to
// another tenant makes a new one.
type Session struct {
	Method  Method
	Tenant  TenantID
	Account Account

	source azcore.TokenCredential
}

// SignInRequiredError means Azure wants to hear from the user. Pass Request to
// Browser.SignIn, because a sign-in that leaves out the scope or claims Azure
// asked for may not satisfy it.
type SignInRequiredError struct {
	Request policy.TokenRequestOptions
	Err     error
}

func (e *SignInRequiredError) Error() string { return "sign-in required: " + e.Err.Error() }
func (e *SignInRequiredError) Unwrap() error { return e.Err }

// OtherUserError means that someone else has signed in to the Azure CLI since
// the session began.
type OtherUserError struct{ Name string }

func (e *OtherUserError) Error() string { return "the Azure CLI is now signed in as " + e.Name }

// Open starts a session with tokens from source in tenant, or in the account's
// own tenant if empty.
func Open(ctx context.Context, method Method, source azcore.TokenCredential, tenant TenantID) (*Session, error) {
	tk, err := credential{source, tenant, ""}.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{armScope}})
	if err != nil {
		return nil, err
	}
	account, in, err := whoIs(tk.Token)
	if err != nil {
		return nil, err
	}
	if tenant != "" && in != tenant {
		return nil, fmt.Errorf("asked for a token in tenant %s but got one for %s", tenant, in)
	}
	return &Session{Method: method, Tenant: in, Account: account, source: source}, nil
}

// Switch opens another tenant with the same sign-in. The current session keeps
// working.
func (s *Session) Switch(ctx context.Context, tenant TenantID) (*Session, error) {
	return Open(ctx, s.Method, s.source, tenant)
}

// Credential authenticates SDK clients in this session's tenant.
func (s *Session) Credential() azcore.TokenCredential {
	return credential{s.source, s.Tenant, s.Account.ObjectID}
}

type credential struct {
	source azcore.TokenCredential
	tenant TenantID
	user   string // object ID in tenant, or empty if not known yet
}

func (c credential) GetToken(ctx context.Context, o policy.TokenRequestOptions) (azcore.AccessToken, error) {
	// A vault names its own tenant, which can differ from its subscription's.
	if o.TenantID == "" {
		o.TenantID = string(c.tenant)
	} else if _, err := ParseTenantID(o.TenantID); err != nil {
		return azcore.AccessToken{}, err
	}
	// azidentity keeps these tokens apart from others, and SDK clients only ask
	// for this kind. Asking for the other kind would mean a second sign-in.
	o.EnableCAE = true
	tk, err := c.source.GetToken(ctx, o)
	if err != nil || c.user == "" {
		return tk, err
	}
	if who, in, err := whoIs(tk.Token); err == nil && in == c.tenant && who.ObjectID != c.user {
		return azcore.AccessToken{}, &OtherUserError{who.Name}
	}
	return tk, nil
}

// whoIs reads the account and tenant from an access token for Azure's
// management API. Azure checks the signature; this is only for display and for
// assigning roles to the user.
func whoIs(token string) (Account, TenantID, error) {
	unreadable := errors.New("could not read the account from Azure's access token")
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Account{}, "", unreadable
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Account{}, "", unreadable
	}
	var claims struct {
		TenantID   string `json:"tid"`
		ObjectID   string `json:"oid"`
		UPN        string `json:"upn"`
		UniqueName string `json:"unique_name"`
		AppID      string `json:"appid"`
		Type       string `json:"idtyp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Account{}, "", unreadable
	}
	tenant, err := ParseTenantID(claims.TenantID)
	if err != nil || claims.ObjectID == "" {
		return Account{}, "", unreadable
	}
	a := Account{ObjectID: claims.ObjectID, IsApp: claims.Type == "app"}
	for _, name := range []string{claims.UPN, strings.TrimPrefix(claims.UniqueName, "live.com#"), claims.AppID} {
		if name != "" {
			a.Name = name
			break
		}
	}
	return a, tenant, nil
}
