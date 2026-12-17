package window

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// behind stands in for Wails. It records what got past Protect.
type behind struct {
	requests []string
}

func (b *behind) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	b.requests = append(b.requests, fmt.Sprintf("%s %s %s", r.Method, r.URL, body))
	if int64(len(body)) != r.ContentLength {
		b.requests = append(b.requests, fmt.Sprintf("wrong content length %d", r.ContentLength))
	}
}

func send(t *testing.T, method, target, body string, header ...string) (*httptest.ResponseRecorder, []string) {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w, b := httptest.NewRecorder(), &behind{}
	Protect(b).ServeHTTP(w, r)
	return w, b.requests
}

func TestTheWindowCallsOnlyTheService(t *testing.T) {
	for object := range 14 {
		for method := range 3 {
			w, got := send(t, "POST", "/wails/runtime", fmt.Sprintf(`{"object":%d,"method":%d,"args":{"call-id":"x"}}`, object, method))
			if allowed := (object == 0 || object == 10) && method == 0; allowed != (len(got) == 1) {
				t.Errorf("object %d method %d: reached Wails %v, want %v", object, method, len(got) == 1, allowed)
			} else if !allowed && w.Code != http.StatusForbidden {
				t.Errorf("object %d method %d: answered %d", object, method, w.Code)
			}
		}
	}
}

// Whatever the guard and Wails could read differently must not get through as
// it came: Wails only ever sees a body that the guard wrote itself.
func TestCallsAreRewritten(t *testing.T) {
	const clean = `POST /wails/runtime {"object":0,"method":0,"args":{"call-id":"x"}}`
	for name, tt := range map[string]struct {
		body string
		want string
	}{
		"plain":             {`{"object":0,"method":0,"args":{"call-id":"x"}}`, clean},
		"other fields":      {`{"object":0,"method":0,"args":{"call-id":"x"},"windowName":"main"}`, clean},
		"spaces and order":  {" {\"args\": {\"call-id\":\"x\"},\n\"method\": 0, \"object\": 0} ", clean},
		"last one refused":  {`{"object":0,"object":9,"method":0}`, ""},
		"last one allowed":  {`{"object":9,"Object":0,"method":0,"args":{"call-id":"x"}}`, clean},
		"second value":      {`{"object":0,"method":0}{"object":9,"method":0}`, ""},
		"no object":         {`{"method":0}`, ""},
		"no method":         {`{"object":0}`, ""},
		"null":              {`null`, ""},
		"not JSON":          {`object=0&method=0`, ""},
		"object as text":    {`{"object":"0","method":0}`, ""},
		"object as a float": {`{"object":0.5,"method":0}`, ""},
		"negative":          {`{"object":-1,"method":0}`, ""},
	} {
		_, got := send(t, "POST", "/wails/runtime?object=9&method=0", tt.body)
		if strings.Join(got, "|") != tt.want {
			t.Errorf("%s: Wails saw %q, want %q", name, got, tt.want)
		}
	}
}

// Some versions of WebKitGTK deliver the body as query parameters.
func TestCallsInTheQuery(t *testing.T) {
	q := func(object, args string) string {
		return "/wails/runtime?" + url.Values{"object": {object}, "method": {"0"}, "args": {args}}.Encode()
	}
	_, got := send(t, "POST", q("0", `{"call-id":"x"}`), "")
	if len(got) != 1 || got[0] != `POST /wails/runtime {"object":0,"method":0,"args":{"call-id":"x"}}` {
		t.Errorf("Wails saw %q", got)
	}
	for _, target := range []string{q("9", `{}`), q("", `{}`), q("0", `{`), q("0x0", `{}`), "/wails/runtime"} {
		if _, got := send(t, "POST", target, ""); len(got) != 0 {
			t.Errorf("%s reached Wails as %q", target, got)
		}
	}
}

func TestOversizedAndSplitCallsAreRefused(t *testing.T) {
	big := `{"object":0,"method":0,"args":"` + strings.Repeat("a", maxCall) + `"}`
	if w, got := send(t, "POST", "/wails/runtime", big); len(got) != 0 || w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("big call: answered %d, Wails saw %d requests", w.Code, len(got))
	}
	// A call sent in pieces would reach Wails before anyone had read all of it.
	if _, got := send(t, "POST", "/wails/runtime", `{"object":0,"method":0}`, "x-wails-chunk-id", "a", "x-wails-chunk-index", "0", "x-wails-chunk-total", "1"); len(got) != 0 {
		t.Errorf("a piece of a call reached Wails: %q", got)
	}
}

func TestOnlyPostCalls(t *testing.T) {
	for _, method := range []string{"GET", "HEAD", "PUT", "OPTIONS", "DELETE"} {
		if _, got := send(t, method, "/wails/runtime", `{"object":0,"method":0}`); len(got) != 0 {
			t.Errorf("%s reached Wails", method)
		}
	}
}

func TestOtherWailsAddressesAreClosed(t *testing.T) {
	for _, path := range []string{
		"/wails", "/wails/", "/wails/runtime/", "/wails/runtime.js", "/wails/transport.js", "/wails/custom.js",
		"/wails/stream/poll", "/wails/stream/send", "/wails/eventpayload/1", "/wails/anything",
	} {
		for _, method := range []string{"GET", "POST"} {
			if w, got := send(t, method, path, ""); len(got) != 0 || w.Code != http.StatusNotFound {
				t.Errorf("%s %s: answered %d, Wails saw %q", method, path, w.Code, got)
			}
		}
	}
}

func TestPagesAreLockedDown(t *testing.T) {
	for _, path := range []string{"/", "/index.html", "/assets/index.js"} {
		w, got := send(t, "GET", path, "")
		if len(got) != 1 {
			t.Fatalf("%s was not served", path)
		}
		csp := "; " + w.Header().Get("Content-Security-Policy") + ";"
		for _, rule := range []string{
			"default-src 'none'", "script-src 'self'", "style-src 'self'", "connect-src 'self'", "base-uri 'none'",
			"form-action 'none'", "frame-ancestors 'none'", "require-trusted-types-for 'script'", "trusted-types 'none'",
			"sandbox allow-scripts allow-same-origin allow-forms",
		} {
			if !strings.Contains(csp, "; "+rule+";") {
				t.Errorf("%s: the policy lacks %q: %s", path, rule, csp)
			}
		}
		if strings.Contains(csp, "unsafe") || strings.Contains(csp, "*") || strings.Contains(csp, "http") {
			t.Errorf("%s: the policy is too loose: %s", path, csp)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Referrer-Policy") != "no-referrer" ||
			w.Header().Get("Connection-Allowlist") != "(response-origin)" {
			t.Errorf("%s: headers %v", path, w.Header())
		}
	}
	if _, got := send(t, "POST", "/", "x"); len(got) != 0 {
		t.Error("a page accepted POST")
	}
}
