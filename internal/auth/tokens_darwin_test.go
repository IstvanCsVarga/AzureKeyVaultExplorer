package auth

import (
	"testing"

	"github.com/AzureAD/microsoft-authentication-extensions-for-go/cache/accessor"
)

func damageTokens(t *testing.T, name string) {
	t.Helper()
	item, err := accessor.New(name, accessor.WithAccount("MSALCache"))
	if err != nil {
		t.Fatal(err)
	}
	if err := item.Write(t.Context(), []byte(`{"RefreshToken":`)); err != nil {
		t.Fatal(err)
	}
}
