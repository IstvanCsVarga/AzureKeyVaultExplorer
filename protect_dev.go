//go:build !production

package main

import (
	"net/http"
	"os"

	"github.com/IstvanCsVarga/strongroom/internal/window"
)

// protect allows "wails3 dev" to load the page from Vite and reload it on every
// change. Release builds do not contain this.
func protect(next http.Handler) http.Handler {
	if os.Getenv("FRONTEND_DEVSERVER_URL") == "" {
		return window.Protect(next)
	}
	return window.Protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self' 'unsafe-inline' data: ws://127.0.0.1:* ws://localhost:*")
		next.ServeHTTP(w, r)
	}))
}
