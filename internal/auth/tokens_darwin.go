package auth

import (
	"context"
	"os"

	"github.com/AzureAD/microsoft-authentication-extensions-for-go/cache/accessor"
)

func tokenDir() (string, error) { return os.UserHomeDir() }

func deleteSecret(ctx context.Context, name string) error {
	item, err := accessor.New(name, accessor.WithAccount("MSALCache"))
	if err != nil {
		return err
	}
	return item.Delete(ctx)
}
