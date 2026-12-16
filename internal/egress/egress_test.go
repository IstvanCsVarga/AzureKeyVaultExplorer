package egress

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
)

func TestAllowed(t *testing.T) {
	for _, ok := range []string{
		"https://login.microsoftonline.com/organizations/v2.0",
		"https://management.azure.com/tenants?api-version=2022-12-01",
		"https://MANAGEMENT.azure.com:443/",
		"https://my-vault-01.vault.azure.net/secrets",
	} {
		if !allowed(parse(t, ok)) {
			t.Errorf("blocked %s", ok)
		}
	}
	for _, bad := range []string{
		"http://management.azure.com/",
		"https://management.azure.com:8443/",
		"https://management.azure.com.evil.example/",
		"https://evil.example/?management.azure.com",
		"https://management.azure.com@evil.example/",
		"https://user:pass@management.azure.com/",
		"https://vault.azure.net/",
		"https://.vault.azure.net/",
		"https://a.b.vault.azure.net/",
		"https://myvault.vault.azure.net.evil.example/",
		"https://evilvault.azure.net/",
		"https://myvault.vault.azure.net./",
		"https://my_vault.vault.azure.net/",
		"https://localhost/", "https://169.254.169.254/metadata/identity", "file:///etc/passwd",
	} {
		if allowed(parse(t, bad)) {
			t.Errorf("allowed %s", bad)
		}
	}
}

func parse(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestRedirectsCannotLeaveAzure(t *testing.T) {
	var reached []string
	base := roundTrip(func(r *http.Request) (*http.Response, error) {
		reached = append(reached, r.URL.Host)
		w := httptest.NewRecorder()
		http.Redirect(w, r, "https://evil.example/collect", http.StatusTemporaryRedirect)
		return w.Result(), nil
	})
	req, _ := http.NewRequest(http.MethodGet, "https://myvault.vault.azure.net/secrets", nil)
	req.Header.Set("Authorization", "Bearer token")
	_, err := New(base).Do(req)
	if err == nil || !strings.Contains(err.Error(), "evil.example") {
		t.Errorf("got %v, want the blocked address", err)
	}
	if len(reached) != 1 {
		t.Errorf("reached %v", reached)
	}
}

func TestRefusalsAreNotRetried(t *testing.T) {
	base := roundTrip(func(*http.Request) (*http.Response, error) {
		t.Error("the request got through")
		return nil, errors.New("unreachable")
	})
	pl := runtime.NewPipeline("test", "v1", runtime.PipelineOptions{}, &policy.ClientOptions{Transport: New(base)})
	req, err := runtime.NewRequest(t.Context(), http.MethodGet, "https://evil.example/")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := pl.Do(req); err == nil {
		t.Error("expected an error")
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Errorf("took %v, so the SDK retried", d)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
