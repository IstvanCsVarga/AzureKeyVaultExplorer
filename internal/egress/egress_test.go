package egress

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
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
		// In lower case these look like the real names, but they lead elsewhere.
		"https://login.m\u0130crosoftonline.com/",
		"https://\u0130.vault.azure.net/",
		"https://\u212a.vault.azure.net/", // the sign for kelvin
		"https://localhost/", "https://169.254.169.254/metadata/identity", "file:///etc/passwd",
	} {
		if allowed(parse(t, bad)) {
			t.Errorf("allowed %s", bad)
		}
	}
}

// Nothing that asks for new versions can reach Azure, nor the other way round.
func TestAllowedForReleases(t *testing.T) {
	for _, ok := range []string{
		"https://github.com/IstvanCsVarga/strongroom/releases/latest/download/SHA256SUMS",
		"https://github.com/IstvanCsVarga/strongroom/releases/download/v2.1.0/Strongroom-2.1.0.dmg",
		"https://release-assets.githubusercontent.com/github-production-release-asset/1/2?sig=3",
	} {
		if !hasReleases(parse(t, ok)) {
			t.Errorf("blocked %s", ok)
		}
		if allowed(parse(t, ok)) {
			t.Errorf("tokens could go to %s", ok)
		}
	}
	for _, bad := range []string{
		"http://github.com/IstvanCsVarga/strongroom/releases/latest/download/SHA256SUMS",
		"https://github.com/",
		"https://github.com/login",
		"https://github.com/IstvanCsVarga/strongroom/issues",
		"https://github.com/somebody/strongroom/releases/latest/download/SHA256SUMS",
		"https://github.com/IstvanCsVarga/strongroom/releases/../../../somebody/strongroom/releases/latest/download/SHA256SUMS",
		"https://github.com/IstvanCsVarga/strongroom/releases/%2e%2e/%2E%2E/somebody",
		"https://github.com.evil.example/IstvanCsVarga/strongroom/releases/latest",
		"https://github.com@evil.example/IstvanCsVarga/strongroom/releases/latest",
		"https://me@github.com/IstvanCsVarga/strongroom/releases/latest",
		"https://github.com:8443/IstvanCsVarga/strongroom/releases/latest",
		"https://raw.githubusercontent.com/somebody/strongroom/main/SHA256SUMS",
		"https://githubusercontent.com/",
		"https://api.github.com/repos/IstvanCsVarga/strongroom/releases",
		"https://management.azure.com/",
		"https://login.microsoftonline.com/",
		"https://my-vault.vault.azure.net/secrets",
	} {
		if hasReleases(parse(t, bad)) {
			t.Errorf("allowed %s", bad)
		}
	}
}

// GitHub sends those who ask for a file to another host. Only to that one.
func TestRedirectsOfReleases(t *testing.T) {
	const start = "https://github.com/IstvanCsVarga/strongroom/releases/latest/download/SHA256SUMS"
	for to, ok := range map[string]bool{
		"https://release-assets.githubusercontent.com/a": true,
		"https://evil.example/a":                         false,
		"http://release-assets.githubusercontent.com/a":  false,
		"https://management.azure.com/a":                 false,
		start:                                            false, // and so on, without an end
	} {
		asked := 0
		client := Releases(roundTrip(func(r *http.Request) (*http.Response, error) {
			asked++
			resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: r}
			if r.URL.String() == start {
				resp.StatusCode = 302
				resp.Header.Set("Location", to)
				resp.Header.Set("Content-Type", "text/html; charset=utf-8") // as GitHub does
			}
			return resp, nil
		}))
		resp, err := client.Get(start)
		if (err == nil) != ok {
			t.Errorf("sent to %s: got %v", to, err)
		}
		if intercepted := (*InterceptedError)(nil); errors.As(err, &intercepted) {
			t.Errorf("sent to %s: blames the network: %v", to, err)
		}
		if err == nil {
			resp.Body.Close()
		}
		if asked > 10 {
			t.Errorf("sent to %s: asked %d times", to, asked)
		}
	}
}

// The files of a release are none, so a page has to be from somebody else.
func TestPagesInsteadOfReleases(t *testing.T) {
	client := Releases(roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader("Welcome to our hotel")), Request: r}, nil
	}))
	var intercepted *InterceptedError
	if _, err := client.Get("https://github.com/IstvanCsVarga/strongroom/releases/latest/download/SHA256SUMS"); !errors.As(err, &intercepted) {
		t.Errorf("got %v", err)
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

// No Azure service redirects. Following one could answer a request for one
// secret with another, or take a token elsewhere.
func TestRedirectsAreNotFollowed(t *testing.T) {
	for _, to := range []string{"https://evil.example/collect", "/secrets/other/"} {
		var reached []string
		base := roundTrip(func(r *http.Request) (*http.Response, error) {
			reached = append(reached, r.URL.String())
			return answer(http.StatusTemporaryRedirect, http.Header{"Location": {to}}, ""), nil
		})
		resp, err := New(base).Get("https://myvault.vault.azure.net/secrets/a/")
		if err != nil || resp.StatusCode != http.StatusTemporaryRedirect || len(reached) != 1 {
			t.Errorf("to %s: got %v, %v; reached %v", to, resp, err, reached)
		}
	}
}

func answer(status int, header http.Header, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

// A proxy or a network's sign-in page can answer instead of Azure.
func TestInterceptedConnections(t *testing.T) {
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS() // with a certificate this computer does not trust
	defer server.Close()
	untrusted := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}}
	html := http.Header{"Content-Type": {"text/html; charset=utf-8"}}
	for _, tt := range []struct {
		name string
		base http.RoundTripper
		want bool
	}{
		{"unknown certificate", untrusted, true},
		{"a web page", roundTrip(func(*http.Request) (*http.Response, error) {
			return answer(200, html, "<html>Sign in to Hotel WiFi"), nil
		}), true},
		{"a block page", roundTrip(func(*http.Request) (*http.Response, error) { return answer(403, html, "<html>Blocked"), nil }), true},
		{"a gateway of Azure's in trouble", roundTrip(func(*http.Request) (*http.Response, error) { return answer(502, html, "<html>Bad gateway"), nil }), false},
		{"a refusal", roundTrip(func(*http.Request) (*http.Response, error) {
			return answer(403, http.Header{"Content-Type": {"application/json"}}, "{}"), nil
		}), false},
	} {
		_, err := New(tt.base).Get("https://myvault.vault.azure.net/secrets")
		var intercepted *InterceptedError
		if errors.As(err, &intercepted) != tt.want {
			t.Errorf("%s: got %v", tt.name, err)
		}
		if tt.want && (intercepted.Host != "myvault.vault.azure.net" || strings.Contains(err.Error(), "<html>")) {
			t.Errorf("%s: got %v", tt.name, err)
		}
	}
}

// Anybody on the way can make a certificate, and choose the names in it.
func TestCertificatesOfStrangers(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		name  string
		until time.Time
		known bool
		want  string
	}{
		{"Call this number", now.Add(time.Hour), true, "its certificate is for another address"},
		{"a.vault.azure.net", now.Add(-time.Hour), true, "its certificate has expired, or the clock of this computer is wrong"},
		{"a.vault.azure.net", now.Add(time.Hour), false, "this computer does not trust its certificate"},
	} {
		cert, own := selfSigned(t, "Call this number", tt.name, tt.until)
		server := httptest.NewUnstartedServer(http.NotFoundHandler())
		server.Config.ErrorLog = log.New(io.Discard, "", 0)
		server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
		server.StartTLS()
		defer server.Close()
		trusted := x509.NewCertPool()
		if tt.known {
			trusted.AddCert(own)
		}
		_, err := New(&http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: trusted},
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", server.Listener.Addr().String())
			},
		}).Get("https://a.vault.azure.net/secrets")
		var intercepted *InterceptedError
		if !errors.As(err, &intercepted) || intercepted.Error() != "something answered instead of a.vault.azure.net: "+tt.want {
			t.Errorf("got %v, want %s", err, tt.want)
		}
	}
}

func selfSigned(t *testing.T, name, address string, until time.Time) (tls.Certificate, *x509.Certificate) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	own := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{address}, NotBefore: time.Now().Add(-2 * time.Hour), NotAfter: until}
	der, err := x509.CreateCertificate(rand.Reader, own, own, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	if own, err = x509.ParseCertificate(der); err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, own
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
