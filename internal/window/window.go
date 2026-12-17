// Package window limits what the app's web view can load and call. The page
// shows text that other people wrote, so it is the least trusted part.
package window

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// maxCall is more than any call needs: Key Vault secrets are at most 25 KB.
const maxCall = 1 << 20

// policy allows the app's own files and nothing else. Two more rules make the
// browser refuse to turn text into markup or code. The last one takes away what
// the page never needs: other windows, downloads, and messages that look as if
// the system had sent them.
const policy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'; require-trusted-types-for 'script'; trusted-types 'none'; " +
	"sandbox allow-scripts allow-same-origin allow-forms"

// Protect wraps everything the window can reach. It has to run before Wails'
// own handlers.
func Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		// That has no rule for WebRTC. This does, in the web view of Windows.
		h.Set("Connection-Allowlist", "(response-origin)")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		switch {
		case r.URL.Path == "/wails/runtime":
			call(w, r, next)
		case r.URL.Path == "/wails" || strings.HasPrefix(r.URL.Path, "/wails/"):
			http.NotFound(w, r)
		case r.Method == http.MethodGet || r.Method == http.MethodHead:
			next.ServeHTTP(w, r)
		default:
			http.Error(w, "pages can only be read", http.StatusMethodNotAllowed)
		}
	})
}

// Wails numbers the things a page may call. These two are the app's own
// service and cancelling a call to it. The rest reaches the clipboard, opens
// URLs, shows dialogs and controls the app.
const (
	service = 0
	cancel  = 10
)

// call passes on calls to the service. It writes them anew, so Wails cannot
// understand a call differently from how it was checked.
func call(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if r.Method != http.MethodPost {
		http.Error(w, "calls have to be sent with POST", http.StatusMethodNotAllowed)
		return
	}
	if r.Header.Get("x-wails-chunk-id") != "" {
		http.Error(w, "calls have to be sent in one piece", http.StatusRequestEntityTooLarge)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCall))
	if err != nil {
		status := http.StatusBadRequest
		if big := (*http.MaxBytesError)(nil); errors.As(err, &big) {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(w, "could not read the call", status)
		return
	}
	var c struct {
		Object *int            `json:"object"`
		Method *int            `json:"method"`
		Args   json.RawMessage `json:"args,omitempty"`
	}
	if len(body) > 0 {
		err = json.Unmarshal(body, &c)
	} else { // WebKitGTK may put the call in the query instead
		q := r.URL.Query()
		if args := q.Get("args"); args != "" {
			c.Args = json.RawMessage(args)
		}
		var err1, err2 error
		c.Object, err1 = number(q.Get("object"))
		c.Method, err2 = number(q.Get("method"))
		err = errors.Join(err1, err2)
	}
	if err != nil || c.Object == nil || c.Method == nil {
		http.Error(w, "could not understand the call", http.StatusBadRequest)
		return
	}
	if (*c.Object != service && *c.Object != cancel) || *c.Method != 0 {
		http.Error(w, "the window may not call this", http.StatusForbidden)
		return
	}
	if body, err = json.Marshal(c); err != nil {
		http.Error(w, "could not understand the call", http.StatusBadRequest)
		return
	}
	r = r.Clone(r.Context())
	r.URL.RawQuery = ""
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	next.ServeHTTP(w, r)
}

func number(s string) (*int, error) {
	n, err := strconv.Atoi(s)
	return &n, err
}
