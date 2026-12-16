// Package egress holds the only HTTP client Strongroom uses. It reaches the
// Azure services the app needs and refuses every other address, so neither a
// redirect nor a forged vault address can carry a token somewhere else.
package egress

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// New returns a client that sends allowed requests through base.
func New(base http.RoundTripper) *http.Client {
	return &http.Client{Transport: guard{base}}
}

type guard struct{ base http.RoundTripper }

// RoundTrip also runs for every redirect.
func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if !allowed(r.URL) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, refusedError(r.URL.Host)
	}
	return g.base.RoundTrip(r)
}

type refusedError string

func (e refusedError) Error() string {
	return fmt.Sprintf("refused to contact %s: it is not an Azure address Strongroom uses", string(e))
}

// NonRetriable tells the Azure SDK that trying again is pointless.
func (refusedError) NonRetriable() {}

var vaultName = regexp.MustCompile(`^[a-z0-9-]+$`)

func allowed(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "login.microsoftonline.com" || host == "management.azure.com" {
		return true
	}
	name, ok := strings.CutSuffix(host, ".vault.azure.net")
	return ok && vaultName.MatchString(name)
}
