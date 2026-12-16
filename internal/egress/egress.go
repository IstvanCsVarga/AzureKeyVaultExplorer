// Package egress holds the only HTTP client Strongroom uses. It reaches the
// Azure services the app needs and refuses every other address, so a forged
// link or vault address cannot carry a token somewhere else.
package egress

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// New returns a client that sends allowed requests through base.
func New(base http.RoundTripper) *http.Client {
	return &http.Client{
		Transport: guard{base},
		// Azure does not redirect, so a redirect is somebody else's doing.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Transport reaches Azure, through a proxy where the user has to use one. The
// proxy only learns which hosts are contacted, because the encrypted connection
// goes through it to Azure.
func Transport() *http.Transport {
	return &http.Transport{
		Proxy: func(r *http.Request) (*url.URL, error) { return system.pick(r) },
		OnProxyConnectResponse: func(_ context.Context, proxy *url.URL, to *http.Request, resp *http.Response) error {
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			host, _, _ := strings.Cut(to.Host, ":")
			return &InterceptedError{host, fmt.Errorf("the proxy %s said %d %s", proxy.Host, resp.StatusCode, http.StatusText(resp.StatusCode))}
		},
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: time.Minute,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
	}
}

type guard struct{ base http.RoundTripper }

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if !allowed(r.URL) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, refusedError(r.URL.Host)
	}
	resp, err := g.base.RoundTrip(r)
	var untrusted *tls.CertificateVerificationError
	if errors.As(err, &untrusted) {
		return nil, &InterceptedError{r.URL.Hostname(), untrusted.Err}
	}
	// Azure answers with JSON, unless one of its own gateways is in trouble.
	if err == nil && resp.StatusCode < 500 && strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		_ = resp.Body.Close()
		return nil, &InterceptedError{r.URL.Hostname(), errors.New("a web page came back")}
	}
	return resp, err
}

// InterceptedError means that something on the way answered, such as a proxy
// that inspects traffic or the sign-in page of a hotel's network.
type InterceptedError struct {
	Host string
	Err  error
}

func (e *InterceptedError) Error() string {
	return fmt.Sprintf("something answered instead of %s: %v", e.Host, e.Err)
}

func (e *InterceptedError) Unwrap() error { return e.Err }

// NonRetriable tells the Azure SDK that trying again is pointless.
func (*InterceptedError) NonRetriable() {}

type refusedError string

func (e refusedError) Error() string {
	return fmt.Sprintf("refused to contact %s: it is not an Azure address Strongroom uses", string(e))
}

func (refusedError) NonRetriable() {}

var vaultName = regexp.MustCompile(`^[a-z0-9-]+$`)

func allowed(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	// ToLower turns letters like İ into plain ones, but their domains are others.
	if strings.ContainsFunc(u.Host, func(r rune) bool { return r > unicode.MaxASCII }) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "login.microsoftonline.com" || host == "management.azure.com" {
		return true
	}
	name, ok := strings.CutSuffix(host, ".vault.azure.net")
	return ok && vaultName.MatchString(name)
}
