package egress

import (
	"cmp"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

// remember is how long an answer of the system counts. Asking can mean to
// fetch a script and run it, but people also change networks.
const remember = time.Minute

// scriptTimeout is how long the script may take that some companies use to
// pick a proxy. Outside their network it often cannot be reached.
const scriptTimeout = 5 * time.Second

var system = proxies{ask: askSystem}

// proxies finds the proxy for a request. Variables such as HTTPS_PROXY come
// first, as for other programs, then the settings of the system.
type proxies struct {
	ask   func(*url.URL) (*url.URL, error)
	mu    sync.Mutex
	known map[string]choice // by host
	// After a failure nobody waits for the next one for a while.
	direct time.Time
}

type choice struct {
	proxy *url.URL
	until time.Time
}

func (p *proxies) pick(r *http.Request) (*url.URL, error) {
	if cmp.Or(os.Getenv("HTTPS_PROXY"), os.Getenv("https_proxy")) != "" {
		return http.ProxyFromEnvironment(r)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if c, ok := p.known[r.URL.Host]; ok && now.Before(c.until) {
		return c.proxy, nil
	}
	if now.Before(p.direct) {
		return nil, nil
	}
	// The path has the names of secrets, which are nothing for a script.
	proxy, err := p.ask(&url.URL{Scheme: r.URL.Scheme, Host: r.URL.Host, Path: "/"})
	now = time.Now()
	if err != nil {
		p.direct = now.Add(remember)
		return nil, nil // as browsers do
	}
	if p.known == nil {
		p.known = map[string]choice{}
	}
	p.known[r.URL.Host] = choice{proxy, now.Add(remember)}
	return proxy, nil
}

// forget is for when the network may be another one. Only a failure is a reason
// to ask for a script again that could not be had, because that can take long.
func (p *proxies) forget(failed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	clear(p.known)
	if failed {
		p.direct = time.Time{}
	}
}
