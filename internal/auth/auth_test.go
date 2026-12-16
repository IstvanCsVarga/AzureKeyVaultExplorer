package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/fake"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resources/armsubscriptions"
	armfake "github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resources/armsubscriptions/fake"
)

const (
	contoso    = TenantID("11111111-1111-1111-1111-111111111111")
	fabrikam   = TenantID("22222222-2222-2222-2222-222222222222")
	vaultScope = "https://vault.azure.net/.default"
)

func jwt(t *testing.T, claims map[string]any) string {
	t.Helper()
	b, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString(b) + ".sig"
}

// fakeCredential records requests and answers with get.
type fakeCredential struct {
	mu    sync.Mutex
	calls []policy.TokenRequestOptions
	get   func(policy.TokenRequestOptions) (azcore.AccessToken, error)
}

func (f *fakeCredential) GetToken(_ context.Context, o policy.TokenRequestOptions) (azcore.AccessToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, o)
	return f.get(o)
}

func always(token string) func(policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return func(policy.TokenRequestOptions) (azcore.AccessToken, error) {
		return azcore.AccessToken{Token: token, ExpiresOn: time.Now().Add(time.Hour)}, nil
	}
}

func TestParseTenantID(t *testing.T) {
	got, err := ParseTenantID("11111111-AAAA-1111-1111-111111111111")
	if err != nil || got != "11111111-aaaa-1111-1111-111111111111" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, bad := range []string{
		"", "contoso.onmicrosoft.com", "organizations", "--debug",
		"11111111-1111-1111-1111-111111111111; rm -rf /",
		"11111111-1111-1111-1111-111111111111\n",
		"$(whoami)", "11111111111111111111111111111111",
	} {
		if got, err := ParseTenantID(bad); err == nil {
			t.Errorf("accepted %q as %q", bad, got)
		}
	}
}

func TestOpenReadsTheAccountFromTheToken(t *testing.T) {
	tests := []struct {
		name   string
		claims map[string]any
		want   Account
	}{
		{"work account", map[string]any{"oid": "o1", "upn": "ana@contoso.com"}, Account{Name: "ana@contoso.com", ObjectID: "o1"}},
		{"guest", map[string]any{"oid": "o2", "unique_name": "ana@gmail.com"}, Account{Name: "ana@gmail.com", ObjectID: "o2"}},
		{"personal account", map[string]any{"oid": "o3", "unique_name": "live.com#ana@outlook.com"}, Account{Name: "ana@outlook.com", ObjectID: "o3"}},
		{"service principal", map[string]any{"oid": "o4", "idtyp": "app", "appid": "app-1"}, Account{Name: "app-1", ObjectID: "o4", IsApp: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.claims["tid"] = string(contoso)
			s, err := Open(t.Context(), MethodCLI, &fakeCredential{get: always(jwt(t, tt.claims))}, "")
			if err != nil {
				t.Fatal(err)
			}
			if s.Account != tt.want || s.Tenant != contoso {
				t.Errorf("got %+v in %s, want %+v", s.Account, s.Tenant, tt.want)
			}
		})
	}
}

func TestOpenRejectsUnreadableTokens(t *testing.T) {
	for _, token := range []string{"", "opaque-token", "aaaa.bbbb.cccc", "aaaa.e30.cccc"} {
		_, err := Open(t.Context(), MethodCLI, &fakeCredential{get: always(token)}, "")
		if err == nil {
			t.Errorf("token %q: expected an error", token)
			continue
		}
		if token != "" && strings.Contains(err.Error(), token) {
			t.Errorf("error repeats the token: %v", err)
		}
	}
}

func TestOpenRejectsATokenForAnotherTenant(t *testing.T) {
	cred := &fakeCredential{get: always(jwt(t, map[string]any{"tid": string(fabrikam), "oid": "o"}))}
	if _, err := Open(t.Context(), MethodCLI, cred, contoso); err == nil {
		t.Error("accepted a token for a different tenant")
	}
}

func TestSessionsStayInTheirTenant(t *testing.T) {
	cred := &fakeCredential{get: func(o policy.TokenRequestOptions) (azcore.AccessToken, error) {
		return always(jwt(t, map[string]any{"tid": o.TenantID, "oid": "oid-in-" + o.TenantID}))(o)
	}}
	first, err := Open(t.Context(), MethodBrowser, cred, contoso)
	if err != nil {
		t.Fatal(err)
	}
	second, err := first.Switch(t.Context(), fabrikam)
	if err != nil {
		t.Fatal(err)
	}
	if first.Tenant != contoso || second.Tenant != fabrikam || second.Method != MethodBrowser {
		t.Errorf("first %s, second %s (%s)", first.Tenant, second.Tenant, second.Method)
	}
	if second.Account.ObjectID != "oid-in-"+string(fabrikam) {
		t.Errorf("object ID %q is not the one in the new tenant", second.Account.ObjectID)
	}
	ask := func(s *Session, tenant string) policy.TokenRequestOptions {
		t.Helper()
		cred.calls = nil
		if _, err := s.Credential().GetToken(t.Context(), policy.TokenRequestOptions{Scopes: []string{vaultScope}, TenantID: tenant}); err != nil {
			t.Fatal(err)
		}
		return cred.calls[0]
	}
	if got := ask(first, ""); got.TenantID != string(contoso) {
		t.Errorf("the first session asked for tenant %q after a switch", got.TenantID)
	}
	if got := ask(second, ""); got.TenantID != string(fabrikam) {
		t.Errorf("the second session asked for tenant %q", got.TenantID)
	}
	// A vault can belong to a different tenant than its subscription, and says so.
	if got := ask(first, string(fabrikam)); got.TenantID != string(fabrikam) {
		t.Errorf("ignored the tenant a vault asked for: %q", got.TenantID)
	}
	if _, err := first.Credential().GetToken(t.Context(), policy.TokenRequestOptions{Scopes: []string{vaultScope}, TenantID: "x --debug"}); err == nil {
		t.Error("accepted a malformed tenant ID")
	}
}

// Somebody can run "az login" as another user while the app is open.
func TestSessionNoticesAnotherUser(t *testing.T) {
	who := "ana"
	cred := &fakeCredential{get: func(o policy.TokenRequestOptions) (azcore.AccessToken, error) {
		return always(jwt(t, map[string]any{"tid": o.TenantID, "oid": who + "-in-" + o.TenantID, "upn": who + "@contoso.com"}))(o)
	}}
	s, err := Open(t.Context(), MethodCLI, cred, contoso)
	if err != nil {
		t.Fatal(err)
	}
	get := func(tenant TenantID) error {
		_, err := s.Credential().GetToken(t.Context(), policy.TokenRequestOptions{Scopes: []string{vaultScope}, TenantID: string(tenant)})
		return err
	}
	if err := errors.Join(get(contoso), get(fabrikam)); err != nil {
		t.Errorf("the same user, also in another tenant: %v", err)
	}
	who = "bob"
	var changed *OtherUserError
	if err := get(contoso); !errors.As(err, &changed) || changed.Name != "bob@contoso.com" {
		t.Errorf("got %v, want OtherUserError for bob", err)
	}

	cred.get = always("not a token we can read")
	if err := get(contoso); err != nil {
		t.Errorf("refused a token for being unreadable: %v", err)
	}
}

func TestTenants(t *testing.T) {
	srv := armfake.TenantsServer{
		NewListPager: func(*armsubscriptions.TenantsClientListOptions) (resp fake.PagerResponder[armsubscriptions.TenantsClientListResponse]) {
			page := func(ts ...*armsubscriptions.TenantIDDescription) armsubscriptions.TenantsClientListResponse {
				return armsubscriptions.TenantsClientListResponse{TenantListResult: armsubscriptions.TenantListResult{Value: ts}}
			}
			resp.AddPage(http.StatusOK, page(
				&armsubscriptions.TenantIDDescription{TenantID: to.Ptr(string(fabrikam)), DisplayName: to.Ptr("fabrikam"), DefaultDomain: to.Ptr("fabrikam.com")},
				&armsubscriptions.TenantIDDescription{TenantID: to.Ptr("33333333-3333-3333-3333-333333333333"), DefaultDomain: to.Ptr("nameless.com")},
			), nil)
			resp.AddPage(http.StatusOK, page(
				&armsubscriptions.TenantIDDescription{TenantID: to.Ptr(string(contoso)), DisplayName: to.Ptr("Contoso")},
				&armsubscriptions.TenantIDDescription{TenantID: to.Ptr("44444444-4444-4444-4444-444444444444")},
				&armsubscriptions.TenantIDDescription{DisplayName: to.Ptr("no ID, unusable")},
				nil,
			), nil)
			return
		},
	}
	opts := &arm.ClientOptions{ClientOptions: policy.ClientOptions{Transport: armfake.NewTenantsServerTransport(&srv)}}
	got, err := Tenants(t.Context(), &fake.TokenCredential{}, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := []Tenant{
		{ID: "44444444-4444-4444-4444-444444444444", Name: "44444444-4444-4444-4444-444444444444"},
		{ID: contoso, Name: "Contoso"},
		{ID: fabrikam, Name: "fabrikam", Domain: "fabrikam.com"},
		{ID: "33333333-3333-3333-3333-333333333333", Name: "nameless.com", Domain: "nameless.com"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
