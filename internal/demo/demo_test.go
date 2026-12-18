package demo_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/IstvanCsVarga/strongroom/internal/app"
	"github.com/IstvanCsVarga/strongroom/internal/azure"
	"github.com/IstvanCsVarga/strongroom/internal/demo"
	"github.com/IstvanCsVarga/strongroom/internal/egress"
	"github.com/IstvanCsVarga/strongroom/internal/search"
	"github.com/IstvanCsVarga/strongroom/internal/store"
)

// Whoever tries the demo should see what a look inside all vaults is good for:
// the same name in several vaults, and vaults that keep it from looking.
func TestALookInsideTheDemo(t *testing.T) {
	settings, err := store.Open(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	made := demo.Azure()
	made.Delay = 0
	s := app.New(app.Options{Auth: &demo.Auth{}, HTTP: egress.New(made), Store: settings, Demo: true})
	if state := s.Start(t.Context()); !state.SignedIn {
		t.Fatalf("not signed in: %+v", state)
	}
	listed, err := s.LookInside(t.Context(), 15)
	look := s.Looked()
	if err != nil || listed != 15 || look.Asked != 15 {
		t.Fatalf("got %d and %+v, %v", listed, look, err)
	}
	found, err := s.FindInside("stripe-api-key", search.Options{})
	var vaults []string
	for _, i := range found.Items {
		vaults = append(vaults, i.Vault)
	}
	if want := []string{"payments-dev", "payments-prod", "payments-stg"}; err != nil || !slices.Equal(vaults, want) {
		t.Errorf("stripe-api-key is in %v, %v; want %v", vaults, err, want)
	}
	why := map[string]azure.Reason{}
	for _, r := range look.Refused {
		why[r.Vault] = r.Problem.Reason
	}
	for vault, reason := range map[string]azure.Reason{
		"people-prod": azure.NoRole, "billing-legacy": azure.NoPolicy, "finance-prod": azure.Firewall, "core-network-prod": azure.PrivateOnly, "reports-2019": azure.Unreachable,
	} {
		if why[vault] != reason {
			t.Errorf("%s refused with %q, want %q", vault, why[vault], reason)
		}
	}
	if len(why) != 5 {
		t.Errorf("refused: %v", why)
	}
}
