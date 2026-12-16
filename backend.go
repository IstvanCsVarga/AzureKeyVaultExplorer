//go:build !demo

package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/IstvanCsVarga/strongroom/internal/app"
	"github.com/IstvanCsVarga/strongroom/internal/auth"
	"github.com/IstvanCsVarga/strongroom/internal/egress"
	"github.com/IstvanCsVarga/strongroom/internal/store"
)

// signIn offers both ways to sign in.
type signIn struct{ *auth.Browser }

func (signIn) FromCLI(ctx context.Context, tenant auth.TenantID) (*auth.Session, error) {
	return auth.FromCLI(ctx, tenant)
}

// backend connects the app to Azure.
func backend() (app.Options, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return app.Options{}, err
	}
	settings, err := store.Open(filepath.Join(dir, "Strongroom", "settings.json"))
	notice := ""
	if err != nil {
		notice = err.Error()
	}
	client := egress.New(egress.Transport())
	return app.Options{Auth: signIn{auth.NewBrowser(client)}, HTTP: client, Store: settings, Notice: notice}, nil
}
