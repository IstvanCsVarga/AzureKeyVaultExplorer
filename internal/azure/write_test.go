package azure

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/IstvanCsVarga/strongroom/internal/fakeazure"
)

// changes lists the requests that could have changed something.
func changes(az *fakeazure.Azure) []string {
	return slices.DeleteFunc(az.Requests(), func(r string) bool { return strings.HasPrefix(r, "GET ") || strings.Contains(r, "ResourceGraph") })
}

func sameProperties(t *testing.T, got Item, want Properties) {
	t.Helper()
	same := func(a, b *time.Time) bool { return a == nil && b == nil || a != nil && b != nil && a.Equal(*b) }
	if got.Enabled != want.Enabled || got.ContentType != want.ContentType || !maps.Equal(got.Tags, want.Tags) || !same(got.Expires, want.Expires) || !same(got.NotBefore, want.NotBefore) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCreateSecret(t *testing.T) {
	later := t0.AddDate(1, 0, 0)
	for name, p := range map[string]Properties{
		"plain":      {Enabled: true, Tags: map[string]string{}},
		"everything": {Enabled: false, NotBefore: &t0, Expires: &later, ContentType: "text/plain", Tags: map[string]string{"team": "payments", "empty": ""}},
	} {
		client, _ := connect(fakeazure.New(vault("myvault")))
		// Line breaks and other characters arrive as they are.
		value := "käse\n\t\"<&>\x00  "
		made, err := client.CreateSecret(t.Context(), "myvault", name, value, p)
		if err != nil {
			t.Fatal(err)
		}
		if made.Name != name || made.Version == "" || made.Created.IsZero() {
			t.Errorf("got %+v", made)
		}
		sameProperties(t, made, p)
		items := all(t, client, "myvault", Secret)
		if len(items) != 1 {
			t.Fatalf("the vault has %d secrets", len(items))
		}
		sameProperties(t, items[0], p)
		if p.Enabled {
			if got, err := client.SecretValue(t.Context(), "myvault", name, made.Version); err != nil || got.Reveal() != value {
				t.Errorf("got %q, %v", got.Reveal(), err)
			}
		}
	}
}

// Key Vault would add a version to a secret that is there already, and everybody
// who uses the secret would get the new value.
func TestCreateSecretLeavesOthersAlone(t *testing.T) {
	v := vault("myvault")
	v.Secrets = []*fakeazure.Object{secret("db-password"), secret("off", &fakeazure.Version{Value: "x", Disabled: true})}
	az := fakeazure.New(v)
	client, _ := connect(az)
	for _, name := range []string{"db-password", "DB-Password", "off"} {
		_, err := client.CreateSecret(t.Context(), "myvault", name, "new", Properties{Enabled: true})
		if p := Explain(err); p == nil || p.Reason != Exists || !strings.Contains(p.Message, name) {
			t.Errorf("%s: got %+v", name, p)
		}
	}
	if c := changes(az); len(c) != 0 {
		t.Errorf("sent %v", c)
	}
}

// Key Vault may send empty pages before the one that holds something.
func TestCreateSecretLooksAtEveryPage(t *testing.T) {
	v := vault("myvault")
	v.Secrets = []*fakeazure.Object{secret("a")}
	az := fakeazure.New(v)
	az.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") == "" || r.URL.Query().Has("$skiptoken") {
			return false
		}
		_, _ = w.Write([]byte(`{"value":[],"nextLink":"https://myvault.vault.azure.net:443/secrets/a/versions?api-version=2025-07-01&$skiptoken=0"}`))
		return true
	}
	client, _ := connect(az)
	_, err := client.CreateSecret(t.Context(), "myvault", "a", "new", Properties{Enabled: true})
	if p := Explain(err); p == nil || p.Reason != Exists {
		t.Errorf("got %+v", p)
	}
	if c := changes(az); len(c) != 0 {
		t.Errorf("sent %v", c)
	}
}

// Azure could say "not found" as well as send an empty list.
func TestCreateSecretAfterNotFound(t *testing.T) {
	az := fakeazure.New(vault("myvault"))
	az.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") == "" || r.Method != http.MethodGet {
			return false
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"SecretNotFound","message":"not here"}}`))
		return true
	}
	client, _ := connect(az)
	if _, err := client.CreateSecret(t.Context(), "myvault", "a", "new", Properties{Enabled: true}); err != nil {
		t.Error(err)
	}
}

// Without an answer to whether the name is taken, nothing is written.
func TestCreateSecretNeedsToKnow(t *testing.T) {
	for _, refuse := range []string{fakeazure.NoRole, fakeazure.NoPolicy, fakeazure.Firewall} {
		v := vault("myvault")
		v.Refuse = refuse
		az := fakeazure.New(v)
		client, _ := connect(az)
		if _, err := client.CreateSecret(t.Context(), "myvault", "a", "new", Properties{Enabled: true}); err == nil {
			t.Errorf("%s: no error", refuse)
		}
		if c := changes(az); len(c) != 0 {
			t.Errorf("%s: sent %v", refuse, c)
		}
	}
}

func TestCreateSecretWithADeletedName(t *testing.T) {
	v := vault("myvault")
	v.Deleted = []string{"a"}
	client, _ := connect(fakeazure.New(v))
	_, err := client.CreateSecret(t.Context(), "myvault", "a", "new", Properties{Enabled: true})
	if p := Explain(err); p == nil || !strings.Contains(p.Message, "deleted but recoverable") {
		t.Errorf("got %+v", p)
	}
}

func TestSetSecretAddsAVersion(t *testing.T) {
	v := vault("myvault")
	v.Secrets = []*fakeazure.Object{secret("a", &fakeazure.Version{ID: "11111111111111111111111111111111", Value: "old", Tags: map[string]string{"old": "tag"}, Created: t0, Updated: t0})}
	client, _ := connect(fakeazure.New(v))
	want := Properties{Enabled: true, Tags: map[string]string{"new": "tag"}}
	added, err := client.SetSecret(t.Context(), "myvault", "a", "new", want)
	if err != nil {
		t.Fatal(err)
	}
	sameProperties(t, added, want)
	versions, err := client.Versions(t.Context(), "myvault", Secret, "a")
	if err != nil || len(versions) != 2 || versions[0].Version != added.Version {
		t.Fatalf("got %+v, %v", versions, err)
	}
	for version, want := range map[string]string{"": "new", added.Version: "new", "11111111111111111111111111111111": "old"} {
		if got, err := client.SecretValue(t.Context(), "myvault", "a", version); err != nil || got.Reveal() != want {
			t.Errorf("version %q: got %q, %v; want %q", version, got.Reveal(), err, want)
		}
	}
}

// Somebody else may be changing the same secret, so only what the user has
// changed goes to Azure.
func TestUpdateSecret(t *testing.T) {
	const version = "11111111111111111111111111111111"
	later := t0.AddDate(1, 0, 0)
	before := Properties{Enabled: true, NotBefore: &t0, Expires: &later, ContentType: "text/plain", Tags: map[string]string{"team": "payments"}}
	with := func(change func(*Properties)) Properties {
		p := before
		change(&p)
		return p
	}
	next := later.AddDate(1, 0, 0)
	for name, tt := range map[string]struct {
		to   Properties
		sent string
	}{
		"nothing":               {before, `{}`},
		"switched off":          {with(func(p *Properties) { p.Enabled = false }), `{"attributes":{"enabled":false}}`},
		"another expiry date":   {with(func(p *Properties) { p.Expires = &next }), `{"attributes":{"exp":1830395045}}`},
		"the same date, copied": {with(func(p *Properties) { p.Expires = new(later.Local()) }), `{}`},
		"no expiry date":        {with(func(p *Properties) { p.Expires = nil }), `{"attributes":{"exp":null}}`},
		"no dates":              {with(func(p *Properties) { p.Expires, p.NotBefore = nil, nil }), `{"attributes":{"exp":null,"nbf":null}}`},
		"another content type":  {with(func(p *Properties) { p.ContentType = "application/json" }), `{"contentType":"application/json"}`},
		"no content type":       {with(func(p *Properties) { p.ContentType = "" }), `{"contentType":""}`},
		"another tag":           {with(func(p *Properties) { p.Tags = map[string]string{"team": "payments", "env": "prod"} }), `{"tags":{"env":"prod","team":"payments"}}`},
		"no tags":               {with(func(p *Properties) { p.Tags = nil }), `{"tags":{}}`},
	} {
		t.Run(name, func(t *testing.T) {
			v := vault("myvault")
			v.Secrets = []*fakeazure.Object{secret("a",
				&fakeazure.Version{ID: version, Value: "old", ContentType: "text/plain", NotBefore: t0, Expires: later, Tags: map[string]string{"team": "payments"}},
				&fakeazure.Version{ID: "22222222222222222222222222222222", Value: "current"},
			)}
			az := fakeazure.New(v)
			var sent []byte
			az.Intercept = func(_ http.ResponseWriter, r *http.Request) bool {
				if r.Method == http.MethodPatch && r.Header.Get("Authorization") != "" {
					sent, _ = io.ReadAll(r.Body)
					r.Body = io.NopCloser(bytes.NewReader(sent))
				}
				return false
			}
			client, _ := connect(az)
			got, err := client.UpdateSecret(t.Context(), "myvault", "a", version, before, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Name != "a" || got.Version != version {
				t.Errorf("got %+v", got)
			}
			sameProperties(t, got, tt.to)
			var a, b any
			if json.Unmarshal(sent, &a) != nil || json.Unmarshal([]byte(tt.sent), &b) != nil {
				t.Fatalf("sent %s", sent)
			}
			if a, b := must(json.Marshal(a)), must(json.Marshal(b)); !bytes.Equal(a, b) {
				t.Errorf("sent %s, want %s", a, b)
			}
			if got, err := client.SecretValue(t.Context(), "myvault", "a", ""); err != nil || got.Reveal() != "current" {
				t.Errorf("the current version is now %q, %v", got.Reveal(), err)
			}
		})
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Microsoft does not say whether a date can be removed. Nobody should believe
// that a secret no longer expires when it does.
func TestUpdateSecretNoticesDatesThatStay(t *testing.T) {
	const version = "11111111111111111111111111111111"
	later := t0.AddDate(1, 0, 0)
	for name, from := range map[string]Properties{"expiry": {Enabled: true, Expires: &later}, "start": {Enabled: true, NotBefore: &t0}} {
		v := vault("myvault")
		v.Secrets = []*fakeazure.Object{secret("a", &fakeazure.Version{ID: version, Value: "x", Expires: value(from.Expires), NotBefore: value(from.NotBefore)})}
		az := fakeazure.New(v)
		az.KeepDates = true
		client, _ := connect(az)
		if _, err := client.UpdateSecret(t.Context(), "myvault", "a", version, from, Properties{Enabled: true}); err == nil || !strings.Contains(err.Error(), "kept") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Between looking and saving, somebody may have added a version. Only the one
// on the screen may change.
func TestUpdateSecretNeedsAVersion(t *testing.T) {
	v := vault("myvault")
	v.Secrets = []*fakeazure.Object{secret("a")}
	az := fakeazure.New(v)
	client, _ := connect(az)
	if _, err := client.UpdateSecret(t.Context(), "myvault", "a", "", Properties{Enabled: true}, Properties{}); err == nil {
		t.Error("no error")
	}
	if len(az.Requests()) != 0 {
		t.Errorf("sent %v", az.Requests())
	}
}

func TestWritesAreRefused(t *testing.T) {
	const version = "11111111111111111111111111111111"
	v := vault("myvault")
	v.Secrets = []*fakeazure.Object{secret("a", &fakeazure.Version{ID: version, Value: "x"})}
	v.ReadOnly = true
	client, _ := connect(fakeazure.New(v))
	_, err1 := client.CreateSecret(t.Context(), "myvault", "b", "new", Properties{Enabled: true})
	_, err2 := client.SetSecret(t.Context(), "myvault", "a", "new", Properties{Enabled: true})
	_, err3 := client.UpdateSecret(t.Context(), "myvault", "a", version, Properties{Enabled: true}, Properties{})
	for i, err := range []error{err1, err2, err3} {
		if p := Explain(err); p == nil || p.Reason != NoRole {
			t.Errorf("%d: got %+v", i, p)
		}
	}
}

// Key Vault's answer to a new secret holds the secret.
func TestWriteErrorsDoNotQuoteTheSecret(t *testing.T) {
	az := fakeazure.New(vault("myvault"))
	az.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") == "" || r.Method == http.MethodGet {
			return false
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"value":"hunter2"}`))
		return true
	}
	client, _ := connect(az)
	if _, err := client.SetSecret(t.Context(), "myvault", "a", "hunter2", Properties{Enabled: true}); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("got %v", err)
	}
}

func TestWritesCheckNames(t *testing.T) {
	az := fakeazure.New(vault("myvault"))
	client, cred := connect(az)
	const version = "11111111111111111111111111111111"
	for _, tt := range [][3]string{{"evil.example/", "a", version}, {"myvault", "../a", version}, {"myvault", "a/b", version}, {"myvault", "", version}, {"myvault", "a", "../x"}} {
		_, err1 := client.UpdateSecret(t.Context(), tt[0], tt[1], tt[2], Properties{}, Properties{Enabled: true})
		if err1 == nil {
			t.Errorf("updated %v", tt)
		}
		if tt[2] != version {
			continue
		}
		_, err2 := client.SetSecret(t.Context(), tt[0], tt[1], "x", Properties{})
		_, err3 := client.CreateSecret(t.Context(), tt[0], tt[1], "x", Properties{})
		if err2 == nil || err3 == nil {
			t.Errorf("wrote %v", tt)
		}
	}
	if n := len(az.Requests()); n != 0 || len(cred.asked) != 0 {
		t.Errorf("%d requests and %d tokens for malformed names", n, len(cred.asked))
	}
}
