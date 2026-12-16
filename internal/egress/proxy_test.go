package egress

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestProxyOfTheSystem(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("https_proxy", "")
	synctest.Test(t, func(t *testing.T) {
		asked, at, fails := 0, "http://proxy.example:8080", error(nil)
		p := proxies{ask: func(u *url.URL) (*url.URL, error) {
			asked++
			if u.Path != "/" || u.RawQuery != "" {
				t.Errorf("the script of a proxy would see %s", u)
			}
			if at == "" || fails != nil {
				return nil, fails
			}
			return parse(t, at), nil
		}}
		check := func(target, want string, questions int) {
			t.Helper()
			asked = 0
			got, err := p.pick(httptest.NewRequest("GET", target, nil))
			if err != nil || (got == nil) != (want == "") || got != nil && got.String() != want {
				t.Errorf("%s goes through %v, %v, want %q", target, got, err, want)
			}
			if asked != questions {
				t.Errorf("%s: asked the system %d times, want %d", target, asked, questions)
			}
		}
		check("https://a.vault.azure.net/secrets", at, 1)
		check("https://a.vault.azure.net/keys", at, 0)
		check("https://b.vault.azure.net/", at, 1) // a script can tell them apart

		// Somebody connects to another network.
		at = ""
		time.Sleep(time.Minute)
		check("https://a.vault.azure.net/secrets", "", 1)
		check("https://a.vault.azure.net/secrets", "", 0)

		// A script that cannot be had may take seconds to say so, and not again for every address.
		time.Sleep(time.Minute)
		fails = errors.New("no such server")
		check("https://a.vault.azure.net/", "", 1)
		check("https://b.vault.azure.net/", "", 0)
		time.Sleep(time.Minute)
		fails, at = nil, "http://proxy.example:8080"
		check("https://b.vault.azure.net/", at, 1)
	})
}

func TestProxyOfTheEnvironment(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://mine.example:3128")
	t.Setenv("NO_PROXY", "b.vault.azure.net")
	p := proxies{ask: func(*url.URL) (*url.URL, error) {
		t.Error("asked the system")
		return nil, nil
	}}
	for target, want := range map[string]string{"https://a.vault.azure.net/": "http://mine.example:3128", "https://b.vault.azure.net/": "<nil>"} {
		if got, err := p.pick(httptest.NewRequest("GET", target, nil)); err != nil || show(got) != want {
			t.Errorf("%s goes through %v, %v, want %s", target, got, err, want)
		}
	}
}

func show(u *url.URL) string {
	if u == nil {
		return "<nil>"
	}
	return u.String()
}

// A script for the settings of a company: one proxy for vaults, another for the rest.
const script = `function FindProxyForURL(url, host) {
	if (url.indexOf("/secrets") >= 0) return "PROXY the-script-sees-names.example:1";
	if (shExpMatch(host, "direct-*.vault.azure.net")) return "DIRECT";
	if (shExpMatch(host, "socks-*.vault.azure.net")) return "SOCKS socks.example:1080";
	if (shExpMatch(host, "*.vault.azure.net")) return "PROXY vaults.example:8080; PROXY second.example:8080; DIRECT";
	return "PROXY rest.example:3128";
}`

// serve offers a script the way a company's server does.
func serve(t *testing.T, script string) string {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if script == "never" {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		_, _ = w.Write([]byte(script))
	}))
	t.Cleanup(func() { s.CloseClientConnections(); s.Close() })
	return s.URL + "/proxy.pac"
}

// through lets the system name a proxy of this test, which answers once and hands
// over all that it gets to read.
func through(t *testing.T, answer string) (seen func() string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 16<<10)
		n, _ := c.Read(b)
		_, _ = c.Write([]byte(answer))
		if !strings.HasPrefix(answer, "HTTP/1.1 200") {
			got <- string(b[:n])
			return
		}
		more, _ := c.Read(b[n:])
		got <- string(b[:n+more])
	}()
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("https_proxy", "")
	before := system.ask
	system.ask = func(*url.URL) (*url.URL, error) { return &url.URL{Scheme: "http", Host: l.Addr().String()}, nil }
	t.Cleanup(func() { system.ask, system.known = before, nil; _ = l.Close() })
	return func() string {
		select {
		case all := <-got:
			return all
		case <-time.After(10 * time.Second):
			return "nothing"
		}
	}
}

func TestProxiesOnlySeeTheHost(t *testing.T) {
	seen := through(t, "HTTP/1.1 200 OK\r\n\r\n")
	r, _ := http.NewRequest("GET", "https://a.vault.azure.net/secrets/payroll", nil)
	r.Header.Set("Authorization", "Bearer eyJ0")
	if _, err := New(Transport()).Do(r); err == nil {
		t.Error("the proxy could answer for the vault")
	}
	got := seen()
	head, rest, _ := strings.Cut(got, "\r\n\r\n")
	if !strings.HasPrefix(head, "CONNECT a.vault.azure.net:443 HTTP/1.1\r\n") || !strings.HasPrefix(rest, "\x16\x03") {
		t.Errorf("the proxy got %q", got)
	}
	if strings.Contains(got, "payroll") || strings.Contains(got, "eyJ0") {
		t.Errorf("the proxy could read %q", got)
	}
}

// What a proxy says is not encrypted, so anybody on the way can have written it.
func TestProxiesThatRefuse(t *testing.T) {
	const noSense = " gave no proper answer"
	for answer, want := range map[string]string{
		"HTTP/1.1 407 Call this number\r\nContent-Length: 0\r\n\r\n":       " said 407 Proxy Authentication Required",
		"HTTP/1.1 200 OK\r\nContent-Length: Call this number\r\n\r\n":      noSense,
		"HTTP/1.1 200 OK\r\nTransfer-Encoding: Call this number\r\n\r\n":   noSense,
		"HTTP/1.1 302 Found\r\nLocation: https://call.this.number\r\n\r\n": " said 302 Found",
		"HTTP/1.1 407 Proxy\r\nCall this number\r\n\r\n":                   noSense,
		"HTTP/1.1 Call this number\r\n\r\n":                                noSense,
		"Call this number\r\n\r\n":                                         noSense,
		"Call-this-number":                                                 noSense,
		"":                                                                 noSense,
	} {
		t.Run(answer, func(t *testing.T) {
			through(t, answer)
			_, err := New(Transport()).Get("https://a.vault.azure.net/secrets")
			var intercepted *InterceptedError
			if !errors.As(err, &intercepted) || !strings.Contains(err.Error(), "the proxy 127.0.0.1:") || !strings.HasSuffix(err.Error(), want) {
				t.Errorf("got %v", err)
			}
		})
	}
}
