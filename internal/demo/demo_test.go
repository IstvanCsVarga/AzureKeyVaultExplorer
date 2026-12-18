package demo_test

import (
	"path/filepath"
	"slices"
	"strings"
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
	found, err := s.FindInside("stripe-api-key", search.Options{}, "")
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

// "The audit says that some secrets never expire." Whoever tries the demo sees
// the lists that a look has for it: what has expired and what expires soon,
// from all vaults, and what has no expiry date at all, with what is disabled
// among it.
func TestWhatExpiresInTheDemo(t *testing.T) {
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
	if listed, err := s.LookInside(t.Context(), 15); err != nil || listed != 15 {
		t.Fatalf("got %d, %v", listed, err)
	}
	list := func(pattern string, expiry app.Expiry) []string {
		found, err := s.FindInside(pattern, search.Options{Regex: true}, expiry)
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, i := range found.Items {
			line := i.Vault + " " + string(i.Kind) + " " + i.Name
			if !i.Enabled {
				line += ", disabled"
			}
			lines = append(lines, line)
		}
		return lines
	}
	payments, web := []string{"payments-dev", "payments-prod", "payments-stg"}, []string{"identity-prod", "shared-with-partner", "web-dev", "web-prod", "web-stg"}
	in := func(vaults []string, what string) (lines []string) {
		for _, v := range vaults {
			lines = append(lines, v+" "+what)
		}
		return lines
	}

	// Each certificate once, without its key and its secret, and nothing that
	// has months to go. What is nearest to today comes first.
	const some = "^(www-contoso-example|pay-contoso-example|paypal-client-secret|stripe-api-key|bank-sftp-password|bank-mutual-tls|receipt-signing)$"
	got := list(some, app.Expired)
	want := slices.Concat(
		in(payments, "secret paypal-client-secret"), // 12 days ago
		in(web, "certificate www-contoso-example"),  // 35 days ago
	)
	if !slices.Equal(got, want) {
		t.Errorf("expired:\n%v, want\n%v", got, want)
	}
	got = list(some, app.ExpiresSoon)
	want = slices.Concat(
		in(payments, "secret stripe-api-key"), // in 9 days
		in(payments, "certificate pay-contoso-example"),
	)
	if !slices.Equal(got, want) {
		t.Errorf("soon:\n%v, want\n%v", got, want)
	}
	// Nine vaults answer and are not empty.
	for expiry, vaults := range map[app.Expiry]int{app.Expired: 9, app.ExpiresSoon: 4} {
		found, err := s.FindInside("", search.Options{}, expiry)
		from := map[string]bool{}
		for _, i := range found.Items {
			from[i.Vault] = true
		}
		if err != nil || len(from) != vaults || found.Total != len(found.Items) {
			t.Errorf("%s: %d of %d from %v, %v", expiry, len(found.Items), found.Total, from, err)
		}
	}

	got = list("^(card-data-encryption|maps-api-key|orders-db-password-old|pay-contoso-example|stripe-api-key)$", app.NoExpiry)
	want = slices.Concat(in(payments, "key card-data-encryption"), in(web, "secret maps-api-key, disabled"), in(payments, "secret orders-db-password-old, disabled"))
	if !slices.Equal(got, want) {
		t.Errorf("no expiry:\n%v, want\n%v", got, want)
	}
	// The vault that everybody has somewhere has more of them than anybody reads.
	if never, err := s.FindInside("", search.Options{}, app.NoExpiry); err != nil || len(never.Items) != 200 || never.Total < 1000 {
		t.Errorf("no expiry: %d of %d, %v", len(never.Items), never.Total, err)
	}
}

// "The new region needs the same secrets." Whoever tries the demo can copy what
// one vault shows into the empty one, and sees what stays behind and why.
func TestACopyInTheDemo(t *testing.T) {
	settings, err := store.Open(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	made := demo.Azure()
	made.Delay = 0
	var asked []app.Question
	s := app.New(app.Options{Auth: &demo.Auth{}, HTTP: egress.New(made), Store: settings, Demo: true, Confirm: func(q app.Question) bool {
		asked = append(asked, q)
		return true
	}})
	if state := s.Start(t.Context()); !state.SignedIn {
		t.Fatalf("not signed in: %+v", state)
	}
	// As the window does it: all secrets in the list that are not a certificate's.
	page, err := s.Items(t.Context(), "payments-prod", azure.Secret, "")
	if err != nil || page.Next != "" {
		t.Fatalf("got %+v, %v", page, err)
	}
	var names []string
	for _, i := range page.Items {
		if !i.Managed {
			names = append(names, i.Name)
		}
	}
	got, err := s.CopySecrets(t.Context(), "payments-prod", names, "sandbox", "")
	if err != nil || len(got.Created) != 15 || !slices.Equal(got.Left, []string{"orders-db-password-old"}) || got.Failed != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(asked) != 1 || asked[0].Title != "Copy 15 secrets to sandbox?" || !strings.Contains(asked[0].Text, "disabled or belong to a certificate: 1 (orders-db-password-old).") {
		t.Errorf("asked %+v", asked)
	}
	// One of them ends with a line break, and that is a part of it.
	was, err1 := s.Reveal(t.Context(), "payments-prod", "fraud-api-token", "")
	is, err2 := s.Reveal(t.Context(), "sandbox", "fraud-api-token", "")
	if err1 != nil || err2 != nil || is != was || !strings.HasSuffix(is, "\n") {
		t.Errorf("the copy is not the same: %v, %v", err1, err2)
	}

	// The vault for development has all of these names, and keeps what it has.
	got, err = s.CopySecrets(t.Context(), "payments-prod", names, "payments-dev", "")
	if err != nil || len(got.Created) != 0 || len(got.Skipped) != 15 || len(asked) != 1 {
		t.Errorf("got %+v, %v after %+v", got, err, asked)
	}
	// Under another name, a copy can stay where it is.
	got, err = s.CopySecrets(t.Context(), "sandbox", []string{"smtp-password"}, "sandbox", "smtp-password-2")
	if err != nil || !slices.Equal(got.Created, []string{"smtp-password-2"}) || len(asked) != 2 || asked[1].Title != "Copy smtp-password to sandbox as smtp-password-2?" {
		t.Errorf("got %+v, %v after %+v", got, err, asked)
	}
}
