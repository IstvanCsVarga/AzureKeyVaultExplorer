//go:build server

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/IstvanCsVarga/strongroom/internal/app"
)

// confirm says yes to everything. There are no dialogs in a browser, and nothing
// to lose in a demo.
func confirm(_ *application.App, _ application.Window, q app.Question) bool {
	fmt.Printf("%s\n%s\n[%s]\n\n", q.Title, q.Text, q.Action)
	return true
}

// savePath puts each file into a new folder.
func savePath(_ *application.App, _ application.Window, title, name string) (string, error) {
	dir, err := os.MkdirTemp("", "strongroom-demo-")
	path := filepath.Join(dir, name)
	fmt.Printf("%s\n%s\n\n", title, path)
	return path, err
}
