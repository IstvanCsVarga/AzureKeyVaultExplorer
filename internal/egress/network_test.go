package egress

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	azruntime "github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
)

// line is a connection that can go dead: what is sent gets lost, and nobody is
// told.
type line struct {
	net.Conn
	dead atomic.Bool
}

func (l *line) Write(b []byte) (int, error) {
	if l.dead.Load() {
		return len(b), nil
	}
	return l.Conn.Write(b)
}

// network leads to a vault that is only there for a test, which runs in a bubble
// of synctest.
type network struct {
	*http.Transport
	mu    sync.Mutex
	lines []*line
	calls chan net.Conn
	over  chan struct{}
	// proxy is asked to let a connection through, if there is one.
	proxy func(n int, c net.Conn) bool
}

func (n *network) Accept() (net.Conn, error) {
	select {
	case c := <-n.calls:
		return c, nil
	case <-n.over:
		return nil, net.ErrClosed
	}
}
func (n *network) Close() error   { close(n.over); return nil }
func (n *network) Addr() net.Addr { return &net.TCPAddr{} }

func newNetwork(t *testing.T, protocol string, vault http.HandlerFunc) *network {
	n := &network{Transport: Transport(), calls: make(chan net.Conn), over: make(chan struct{})}
	own, parsed := selfSigned(t, "a vault", "a.vault.azure.net", time.Now().Add(365*24*time.Hour))
	n.TLSClientConfig.RootCAs = x509.NewCertPool()
	n.TLSClientConfig.RootCAs.AddCert(parsed)
	n.Proxy = nil
	n.DialContext = func(context.Context, string, string) (net.Conn, error) {
		here, there := net.Pipe()
		l := &line{Conn: here}
		n.mu.Lock()
		defer n.mu.Unlock()
		n.lines = append(n.lines, l)
		go func(i int) {
			if n.proxy == nil || n.proxy(i, there) {
				select {
				case n.calls <- there:
				case <-n.over:
				}
			}
		}(len(n.lines))
		return l, nil
	}
	server := &http.Server{
		Handler: vault, ErrorLog: log.New(io.Discard, "", 0), Protocols: new(http.Protocols),
		// Both ends would wait for the other to read the tickets.
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{own}, SessionTicketsDisabled: true},
	}
	server.Protocols.SetHTTP1(protocol == "HTTP/1.1")
	server.Protocols.SetHTTP2(protocol == "HTTP/2.0")
	go func() { _ = server.ServeTLS(n, "", "") }()
	t.Cleanup(func() {
		n.CloseIdleConnections()
		_ = server.Close()
	})
	return n
}

// get asks the vault the way the app does, so it is tried again if that makes
// sense.
func get(t *testing.T, client *http.Client) (status int, err error) {
	pl := azruntime.NewPipeline("test", "v1", azruntime.PipelineOptions{}, &policy.ClientOptions{Transport: client})
	r, err := azruntime.NewRequest(t.Context(), http.MethodGet, "https://a.vault.azure.net/secrets")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := pl.Do(r)
	if err != nil {
		return 0, err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, resp.Body.Close()
}

func answerOK(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{}") }

// A VPN that comes up, another network or a router that starts again: open
// connections can lead nowhere from one moment to the next.
func TestConnectionsThatGoDead(t *testing.T) {
	for protocol, patience := range map[string]time.Duration{"HTTP/2.0": 20 * time.Second, "HTTP/1.1": 65 * time.Second} {
		t.Run(protocol, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				used := ""
				n := newNetwork(t, protocol, func(w http.ResponseWriter, r *http.Request) { used = r.Proto; answerOK(w, r) })
				client := New(n)
				if status, err := get(t, client); status != http.StatusOK || used != protocol {
					t.Fatalf("got %d, %v with %s", status, err, used)
				}
				n.lines[0].dead.Store(true)
				start := time.Now()
				status, err := get(t, client)
				if took := time.Since(start); status != http.StatusOK || took > patience {
					t.Errorf("after %v: %d, %v", took, status, err)
				}
			})
		})
	}
}

// Timers stand still while the computer sleeps, so none of them can tell that a
// connection is from yesterday.
func TestConnectionsFromBeforeTheSleep(t *testing.T) {
	for _, protocol := range []string{"HTTP/2.0", "HTTP/1.1"} {
		t.Run(protocol, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				n := newNetwork(t, protocol, answerOK)
				n.IdleConnTimeout, n.HTTP2 = 0, nil
				client := New(n)
				if status, err := get(t, client); status != http.StatusOK {
					t.Fatalf("got %d, %v", status, err)
				}
				n.lines[0].dead.Store(true)
				time.Sleep(8 * time.Hour)
				start := time.Now()
				status, err := get(t, client)
				if took := time.Since(start); status != http.StatusOK || took > time.Second {
					t.Errorf("after %v: %d, %v", took, status, err)
				}
			})
		})
	}
}

// askedFor has requests take the proxy that ask names, and counts how often it
// was asked.
func (n *network) askedFor(t *testing.T, ask func() (*url.URL, error)) (asked *int) {
	asked = new(int)
	before := system.ask
	system.ask = func(*url.URL) (*url.URL, error) { *asked++; return ask() }
	t.Cleanup(func() { system.ask, system.known, system.direct = before, nil, time.Time{} })
	t.Setenv("HTTPS_PROXY", "")
	n.Proxy = Transport().Proxy
	return asked
}

func noProxy() (*url.URL, error) { return nil, nil }

// "Connect to your VPN, then try again" only helps if that takes the new way.
func TestTryingAgainTakesANewWay(t *testing.T) {
	for _, protocol := range []string{"HTTP/2.0", "HTTP/1.1"} {
		t.Run(protocol, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				says := 0
				n := newNetwork(t, protocol, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(says) })
				asked := n.askedFor(t, noProxy)
				client := New(n)
				for _, want := range []int{1, 2} {
					// A vault first says 401, to tell who it trusts. 403 is for a
					// missing role as well.
					for _, says = range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusOK} {
						if status, err := get(t, client); status != says || len(n.lines) != want || *asked != want {
							t.Errorf("got %d, %v over %d connections, and the system was asked %d times for a proxy, want %d and %[5]d", status, err, len(n.lines), *asked, want)
						}
					}
					client.CloseIdleConnections()
				}
			})
		})
	}
}

// Whoever connects to a VPN, or leaves it, can need another proxy at once.
func TestTryingAgainAsksForTheProxy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := newNetwork(t, "HTTP/2.0", answerOK)
		company, inside := &url.URL{Scheme: "http", Host: "proxy.example:8080"}, false
		asked := n.askedFor(t, func() (*url.URL, error) {
			if !inside {
				return nil, errors.New("the script for proxies is only there inside")
			}
			return company, nil
		})
		n.proxy = func(_ int, c net.Conn) bool { return !inside || connect(c, established) }
		dial := n.DialContext
		n.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			if inside != (address == company.Host) {
				return nil, &net.OpError{Op: "dial", Net: network, Err: errors.New("network is unreachable")}
			}
			return dial(ctx, network, address)
		}
		client := New(n)
		for range 2 {
			if status, err := get(t, client); status != http.StatusOK || *asked != 1 {
				t.Errorf("got %d, %v, after asking %d times for the script", status, err, *asked)
			}
			time.Sleep(40 * time.Second) // no reason to wait for it again
		}
		for range 4 {
			start := time.Now()
			if status, err := get(t, client); status != http.StatusOK || time.Since(start) > 20*time.Second {
				t.Errorf("inside: %v, after %v: %d, %v", inside, time.Since(start), status, err)
			}
			inside = !inside
			n.lines[len(n.lines)-1].dead.Store(true)
		}
	})
}

// Going from one item to the next gives up one request after the other, which
// says nothing about the network. Whoever has waited for long may have no
// connection any more.
func TestGivingUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := newNetwork(t, "HTTP/2.0", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Second)
			answerOK(w, r)
		})
		asked := n.askedFor(t, noProxy)
		client := New(n)
		giveUpAfter := func(d time.Duration) {
			ctx, cancel := context.WithCancel(t.Context())
			time.AfterFunc(d, cancel)
			r, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://a.vault.azure.net/secrets", nil)
			if _, err := client.Do(r); !errors.Is(err, context.Canceled) {
				t.Errorf("got %v", err)
			}
			synctest.Wait()
		}
		for range 3 {
			giveUpAfter(100 * time.Millisecond)
		}
		if status, err := get(t, client); status != http.StatusOK || len(n.lines) != 1 || *asked != 1 {
			t.Errorf("got %d, %v over %d connections, and the system was asked %d times for a proxy", status, err, len(n.lines), *asked)
		}
		n.lines[0].dead.Store(true)
		giveUpAfter(3 * time.Second)
		start := time.Now()
		if status, err := get(t, client); status != http.StatusOK || time.Since(start) > 2*time.Second {
			t.Errorf("after %v: %d, %v", time.Since(start), status, err)
		}
	})
}

// unhurried lets others go first while it closes connections.
type unhurried struct{ *network }

func (u unhurried) CloseIdleConnections() {
	for range 1000 {
		runtime.Gosched()
	}
	u.network.CloseIdleConnections()
}

// The app asks a vault for secrets, keys and certificates at once. If one of
// them took the old connection, the others would end up there as well.
func TestTryingAgainWithSeveralRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := newNetwork(t, "HTTP/2.0", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Second)
			answerOK(w, r)
		})
		client := New(unhurried{n})
		if status, err := get(t, client); status != http.StatusOK {
			t.Fatalf("got %d, %v", status, err)
		}
		client.CloseIdleConnections()
		var all sync.WaitGroup
		for range 3 {
			all.Go(func() { _, _ = get(t, client) })
		}
		all.Wait()
		synctest.Wait()
		if len(n.lines) == 1 {
			t.Error("all of them took the old connection")
		}
	})
}

// connect answers a CONNECT, or hangs up if there is nothing to say.
func connect(c net.Conn, answer string) bool {
	if _, err := http.ReadRequest(bufio.NewReader(c)); err != nil {
		return false
	}
	_, _ = io.WriteString(c, answer)
	if answer != established {
		_ = c.Close()
	}
	return answer == established
}

const established = "HTTP/1.1 200 Connection established\r\n\r\n"

func (n *network) through(proxy func(i int, c net.Conn) bool) {
	n.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: "proxy.example:8080"})
	n.proxy = proxy
}

// A proxy that hangs up, or cannot reach the vault, is not somebody who answers
// in its place.
func TestProxiesInTrouble(t *testing.T) {
	for answer, want := range map[string]string{
		"":                                      "unexpected EOF",
		"HTTP/1.1 200 OK\r\nVia: ":              "unexpected EOF",
		"HTTP/1.1 502 Call this number\r\n\r\n": "the proxy proxy.example:8080 said 502 Bad Gateway",
		"HTTP/1.1 503 Call this number\r\n\r\n": "the proxy proxy.example:8080 said 503 Service Unavailable", // the usual one for a name that nobody knows
	} {
		t.Run(answer, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				n := newNetwork(t, "HTTP/1.1", answerOK)
				n.through(func(i int, c net.Conn) bool {
					if i == 2 {
						return connect(c, established)
					}
					return connect(c, answer)
				})
				client := New(n)
				_, err := client.Get("https://a.vault.azure.net/secrets")
				var intercepted *InterceptedError
				if err == nil || errors.As(err, &intercepted) || !strings.HasSuffix(err.Error(), ": "+want) {
					t.Errorf("got %v", err)
				}
				n.lines = nil
				if status, err := get(t, client); status != http.StatusOK {
					t.Errorf("after one more try: %d, %v", status, err)
				}
			})
		})
	}
}

// While a request waits for a connection of its own, it can get one that has
// become free. What happens there is not the proxy's fault, and a change that
// was sent may have been made.
func TestARequestThatWasSentIsNotTheProxysFault(t *testing.T) {
	for _, protocol := range []string{"HTTP/2.0", "HTTP/1.1"} {
		t.Run(protocol, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				saved := 0
				n := newNetwork(t, protocol, func(_ http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodPut {
						saved++
						panic(http.ErrAbortHandler) // so there is no answer
					}
				})
				first, second := make(chan struct{}), make(chan struct{})
				defer close(second)
				n.through(func(i int, c net.Conn) bool {
					if i == 1 {
						<-first
						return connect(c, established)
					}
					_, _ = http.ReadRequest(bufio.NewReader(c))
					<-second
					return false
				})
				client := New(n)
				go func() { _, _ = get(t, client) }()
				synctest.Wait()
				failed := make(chan error, 1)
				go func() {
					r, _ := http.NewRequestWithContext(t.Context(), http.MethodPut, "https://a.vault.azure.net/secrets/a", strings.NewReader("{}"))
					_, err := client.Do(r)
					failed <- err
				}()
				synctest.Wait()
				close(first)
				err := <-failed
				var intercepted *InterceptedError
				if saved != 1 || len(n.lines) != 2 || err == nil || errors.As(err, &intercepted) {
					t.Errorf("saved %d times over %d connections, and got %v", saved, len(n.lines), err)
				}
			})
		})
	}
}
