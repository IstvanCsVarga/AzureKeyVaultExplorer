package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/IstvanCsVarga/strongroom/internal/azure"
	"github.com/IstvanCsVarga/strongroom/internal/fakeazure"
)

// twin is a secret as payments-prod has it, for another vault, after change
// has seen it.
func twin(n int, change func(*fakeazure.Version)) *fakeazure.Object {
	v := &fakeazure.Version{ID: versionA, Value: fmt.Sprintf("value %02d", n), Created: time.Unix(2, 0), ContentType: "text/plain", Tags: map[string]string{"team": fmt.Sprintf("team%02d", n)}}
	if change != nil {
		change(v)
	}
	return &fakeazure.Object{Name: fmt.Sprintf("api-key-%02d", n), Versions: []*fakeazure.Version{v}}
}

// apart leaves payments-prod seven secrets and a certificate, and gives
// payments-dev most of them: some with the same value and some with another
// one, some that Azure gives out and some that it does not.
func apart(f *fixture) {
	f.azure.Change(func() {
		prod, dev := f.vaults[0], f.vaults[1]
		prod.Secrets = prod.Secrets[:7]
		prod.Secrets[5].Versions[1].Disabled = true
		prod.AddCertificate("tls", "tls", time.Unix(1, 0), time.Unix(2, 0))
		spelled := twin(0, nil)
		spelled.Name = "API-Key-00" // names are the same in any case
		dev.Secrets = []*fakeazure.Object{
			spelled,
			twin(1, func(v *fakeazure.Version) { v.Value += " " }),
			twin(2, func(v *fakeazure.Version) { v.Disabled = true }),
			twin(3, func(v *fakeazure.Version) { v.ContentType = "application/json" }),
			twin(4, func(v *fakeazure.Version) { v.Value = "another" }),
			twin(5, nil),
			theirs("only-dev"),
		}
		dev.AddCertificate("tls", "tls", time.Unix(1, 0), time.Unix(2, 0))
	})
}

// verdicts is what Go has told about the values of each name.
func verdicts(c *Comparison) map[string]Verdict {
	told := map[string]Verdict{}
	for _, r := range c.Rows {
		told[r.Name] = r.Values
	}
	return told
}

// read lists the requests for values that one vault got.
func (f *fixture) read(vault string) []string {
	return slices.DeleteFunc(f.values(), func(r string) bool { return !strings.Contains(r, " "+vault+" ") })
}

// "Staging works and production does not. Which secret is missing or
// different?" Go puts the lists of two vaults together: one row for each name,
// with where it is and what the lists say differently about it. That takes no
// value and no question.
func TestCompare(t *testing.T) {
	f := signedIn(t)
	until := time.Date(2031, 3, 4, 5, 6, 7, 0, time.UTC)
	f.azure.Change(func() {
		f.vaults[0].Secrets[0].Versions[1].Expires = until
		f.vaults[0].Secrets[6].Versions[1].Expires = until
		same := twin(0, func(v *fakeazure.Version) { v.Expires = until })
		same.Name = "API-Key-00" // names are the same in any case
		f.vaults[1].Secrets = []*fakeazure.Object{
			same,
			twin(1, func(v *fakeazure.Version) { v.Expires = until }),
			twin(2, func(v *fakeazure.Version) { v.Disabled = true }),
			twin(3, func(v *fakeazure.Version) { v.ContentType = "application/json" }),
			twin(4, func(v *fakeazure.Version) { v.Tags = map[string]string{"team": "team04", "owner": "ada"} }),
			twin(5, func(v *fakeazure.Version) { v.Value = "another value" }), // which no list tells
			twin(6, func(v *fakeazure.Version) { v.Expires = until.Add(time.Second) }),
			// On the second page of the first vault's list.
			twin(29, func(v *fakeazure.Version) { v.Expires, v.Disabled, v.ContentType, v.Tags = until, true, "", nil }),
			theirs("only-dev"),
		}
	})
	// The window can write the names of the vaults as it likes.
	got, err := f.Compare(t.Context(), "Payments-Prod", "PAYMENTS-DEV")
	if err != nil || got.Problem != nil || got.Vault != "" || got.Failed != "" || len(got.Rows) != 31 {
		t.Fatalf("got %+v, %v", got, err)
	}
	rows := map[string]Compared{}
	var names []string
	for _, r := range got.Rows {
		rows[r.Name] = r
		names = append(names, r.Name)
	}
	if !slices.IsSorted(names) || names[0] != "api-key-00" || names[30] != "only-dev" {
		t.Errorf("the rows are %q", names)
	}
	for name, want := range map[string]struct {
		one, other bool
		differs    Differing
	}{
		"api-key-00": {true, true, Differing{}},
		"api-key-01": {true, true, Differing{Expires: true}},
		"api-key-02": {true, true, Differing{Enabled: true}},
		"api-key-03": {true, true, Differing{ContentType: true}},
		"api-key-04": {true, true, Differing{Tags: true}},
		"api-key-05": {true, true, Differing{}},
		"api-key-06": {true, true, Differing{Expires: true}},
		"api-key-07": {true, false, Differing{}},
		"api-key-28": {true, false, Differing{}},
		"api-key-29": {true, true, Differing{Expires: true, Enabled: true, ContentType: true, Tags: true}},
		"only-dev":   {false, true, Differing{}},
	} {
		r, ok := rows[name]
		if !ok || (r.One != nil) != want.one || (r.Other != nil) != want.other || r.Differs != want.differs || r.Values != "" {
			t.Errorf("%s: got %+v", name, r)
		}
	}
	// The window shows what each vault has where they differ.
	if r := rows["api-key-01"]; r.One.Expires != nil || r.Other.Expires == nil || !r.Other.Expires.Equal(until) {
		t.Errorf("api-key-01 expires %v and %v", r.One.Expires, r.Other.Expires)
	}
	if r := rows["api-key-29"]; !r.One.Enabled || r.Other.Enabled || r.One.ContentType != "text/plain" || r.Other.ContentType != "" || r.One.Tags["team"] != "team29" || len(r.Other.Tags) != 0 {
		t.Errorf("api-key-29: got %+v and %+v", r.One, r.Other)
	}
	// Only the lists were read.
	for _, vault := range []string{"payments-prod", "payments-dev"} {
		if asked := f.asksFor(vault); len(asked) == 0 || slices.ContainsFunc(asked, func(r string) bool { return r != "GET "+vault+" /secrets" }) {
			t.Errorf("%s was asked for %q", vault, asked)
		}
	}
	if len(f.questions) != 0 {
		t.Errorf("asked %+v", f.questions)
	}
	if text, err := json.Marshal(got); err != nil || strings.Contains(string(text), "value 0") || strings.Contains(string(text), "another value") || strings.Contains(string(text), "theirs") {
		t.Errorf("the window gets %s, %v", text, err)
	}
}

// Azure gives a list in pages, and a vault can change between two of them. So
// a list can name a secret twice. The name is taken as it came first, whether
// the other vault has it or not.
func TestCompareOfListsThatRepeatThemselves(t *testing.T) {
	f := signedIn(t)
	apart(f)
	before, err := f.Compare(t.Context(), "payments-prod", "payments-dev")
	if err != nil || before.Problem != nil || len(before.Rows) != 9 {
		t.Fatalf("got %+v, %v", before, err)
	}
	again := func(name string, n int) *fakeazure.Object {
		o := twin(n, func(v *fakeazure.Version) {
			v.ContentType, v.Tags, v.Disabled = "again", map[string]string{"said": "twice"}, true
		})
		o.Name = name
		return o
	}
	f.azure.Change(func() {
		prod, dev := f.vaults[0], f.vaults[1]
		prod.Secrets = append(prod.Secrets, again("API-KEY-06", 6), again("api-key-03", 3)) // which only this vault has, and which both have
		dev.Secrets = append(dev.Secrets, again("ONLY-DEV", 7), again("API-KEY-04", 4))
	})
	after, err := f.Compare(t.Context(), "payments-prod", "payments-dev")
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Errorf("got %+v, %v", after, err)
	}
}

// Nobody can say what is missing in a vault that does not show its list. The
// window hears which of the two it is, so that people know where to ask for what.
func TestCompareNeedsBothLists(t *testing.T) {
	for n, vault := range []string{"payments-prod", "payments-dev"} {
		f := signedIn(t)
		f.azure.Change(func() { f.vaults[n].Refuse = fakeazure.Firewall })
		got, err := f.Compare(t.Context(), "Payments-Prod", "Payments-Dev")
		if err != nil || got.Problem == nil || got.Problem.Reason != azure.Firewall || !reflect.DeepEqual(got, Comparison{Vault: vault, Problem: got.Problem}) {
			t.Errorf("%s: got %+v, %v", vault, got, err)
		}
		// Neither are values compared then, and nobody is asked.
		values, err := f.CompareValues(t.Context(), "Payments-Prod", "Payments-Dev")
		if err != nil || values == nil || values.Problem == nil || values.Problem.Reason != azure.Firewall || !reflect.DeepEqual(values, &Comparison{Vault: vault, Problem: values.Problem}) {
			t.Errorf("%s: values: got %+v, %v", vault, values, err)
		}
		if len(f.questions) != 0 || len(f.values()) != 0 {
			t.Errorf("%s: asked %+v, read %q", vault, f.questions, f.values())
		}
	}
}

// The window names two vaults, and Go checks both before it asks Azure or the
// user anything. They have to be vaults that the window may reach, and two of
// them.
func TestCompareChecksWhatTheWindowSends(t *testing.T) {
	f := signedIn(t)
	ctx := t.Context()
	apart(f)
	f.azure.Add(&fakeazure.Vault{Name: "build-agents", Unlisted: true, Secrets: []*fakeazure.Object{twin(0, nil)}})
	for _, other := range []string{"payments-prod", "PAYMENTS-PROD", "", "evil.example/", "payments-dev.evil.example", "payments-dev\nClick Compare", "no-such-vault", "build-agents"} {
		for _, pair := range [][2]string{{"payments-prod", other}, {other, "payments-prod"}} {
			if got, err := f.Compare(ctx, pair[0], pair[1]); err == nil {
				t.Errorf("%q: got %+v", pair, got)
			}
			if got, err := f.CompareValues(ctx, pair[0], pair[1]); got != nil || err == nil {
				t.Errorf("%q: values: got %+v, %v", pair, got, err)
			}
		}
	}
	if asked := slices.Concat(f.asksFor("payments-prod"), f.asksFor("payments-dev"), f.asksFor("build-agents")); len(f.questions) != 0 || len(asked) != 0 {
		t.Errorf("asked %+v and %q", f.questions, asked)
	}

	// A vault that somebody has opened by its name is as good as one that Azure
	// lists: its values go nowhere.
	if ok, err := f.AllowVault(ctx, "build-agents"); !ok || err != nil {
		t.Fatalf("got %v, %v", ok, err)
	}
	f.questions = nil
	got, err := f.CompareValues(ctx, "PAYMENTS-PROD", "Build-Agents")
	if err != nil || got == nil || verdicts(got)["api-key-00"] != Same {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(f.questions) != 1 || f.questions[0].Title != "Compare the values of api-key-00?" || !strings.HasPrefix(f.questions[0].Text, "In payments-prod and build-agents.\n") {
		t.Errorf("asked %+v", f.questions)
	}
}

// When somebody asks for it, Go reads the current version of each secret that
// both vaults have, and tells whether the two values are the same. The window
// sends the names of two vaults and gets one word for each secret: never a
// value, and nothing about one that was not read.
func TestCompareValues(t *testing.T) {
	f := signedIn(t)
	apart(f)
	got, err := f.CompareValues(t.Context(), "payments-prod", "payments-dev")
	if err != nil || got == nil || got.Problem != nil || got.Failed != "" || got.Vault != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
	want := map[string]Verdict{
		"api-key-00": Same, "api-key-01": Different, // which ends with a space
		"api-key-02": Off, "api-key-03": Same, "api-key-04": Different, "api-key-05": Off,
		"api-key-06": "", "only-dev": "", "tls": Private,
	}
	if told := verdicts(got); !reflect.DeepEqual(told, want) {
		t.Errorf("got %v, want %v", told, want)
	}
	// What the lists say comes along, as it was when the values were read.
	if r := got.Rows[3]; r.Name != "api-key-03" || r.Differs != (Differing{ContentType: true}) || r.One == nil || r.Other == nil {
		t.Errorf("got %+v", r)
	}
	// Each value once, from the vault's own spelling of the name, and none that
	// Azure would not give out or that holds a private key.
	for vault, first := range map[string]string{"payments-prod": "api-key-00", "payments-dev": "API-Key-00"} {
		asked := "GET " + vault + " /secrets/"
		if read := f.read(vault); !slices.Equal(read, []string{asked + first + "/", asked + "api-key-01/", asked + "api-key-03/", asked + "api-key-04/"}) {
			t.Errorf("read %q", read)
		}
	}
	text, err := json.Marshal(got)
	for _, value := range []string{"value 0", "another", "theirs", "old"} {
		if err != nil || strings.Contains(string(text), value) {
			t.Errorf("the window gets %s, %v", text, err)
		}
	}
	if sent := f.changes(); len(sent) != 0 {
		t.Errorf("sent %q", sent)
	}

	// Nobody is asked about reading nothing.
	f.questions = nil
	f.azure.Change(func() { f.vaults[1].Secrets = f.vaults[1].Secrets[5:] })
	got, err = f.CompareValues(t.Context(), "payments-prod", "payments-dev")
	if err != nil || got == nil || len(got.Rows) != 9 || verdicts(got)["api-key-05"] != Off || verdicts(got)["tls"] != Private || len(f.questions) != 0 || len(f.read("payments-prod")) != 4 {
		t.Errorf("got %+v, %v, asked %+v, read %q", got, err, f.questions, f.read("payments-prod"))
	}
}

// One yes is for all of them. The question says how many secrets are read from
// which two vaults, that the logs of both will show it, and that no value is
// shown or kept.
func TestCompareValuesSayWhatTheyDo(t *testing.T) {
	const one = "\nStrongroom reads its current value from both vaults, and the logs of both will show that. It only tells you whether the two values are the same: no value is shown or kept."
	const more = "\nStrongroom reads the current value of each from both vaults, and the logs of both will show that. It only tells you whether the two values are the same: no value is shown or kept."
	for name, tt := range map[string]struct {
		vaults [2]string
		theirs func() []*fakeazure.Object
		want   Question
	}{
		"one": {[2]string{"payments-prod", "payments-dev"}, func() []*fakeazure.Object { return []*fakeazure.Object{twin(3, nil)} }, Question{
			"Compare the values of api-key-03?", "In payments-prod and payments-dev." + one, "Compare",
		}},
		// The question has Azure's names of the vaults, in the order of the window.
		"some, and some that are left out": {[2]string{"PAYMENTS-DEV", "Payments-Prod"}, func() []*fakeazure.Object {
			return []*fakeazure.Object{twin(3, nil), twin(4, nil), twin(5, func(v *fakeazure.Version) { v.Disabled = true }), twin(6, func(v *fakeazure.Version) { v.Managed = true })}
		}, Question{
			"Compare the values of 2 secrets?",
			"In payments-dev and payments-prod: api-key-03, api-key-04." + more + "\nLeft out, because they are disabled or belong to a certificate: 2 (api-key-05, api-key-06).",
			"Compare",
		}},
		"many": {[2]string{"payments-prod", "payments-dev"}, func() []*fakeazure.Object {
			var all []*fakeazure.Object
			for n := range 20 {
				all = append(all, twin(n, func(v *fakeazure.Version) { v.Disabled, v.Managed = n > 14 && n < 19, n == 19 }))
			}
			return all
		}, Question{
			"Compare the values of 15 secrets?",
			"In payments-prod and payments-dev: api-key-00, api-key-01, api-key-02, api-key-03, api-key-04, api-key-05, api-key-06, api-key-07, api-key-08, api-key-09, api-key-10, api-key-11 and 3 more." + more +
				"\nLeft out, because they are disabled or belong to a certificate: 5 (api-key-15, api-key-16, api-key-17 and 2 more).",
			"Compare",
		}},
	} {
		f := signedIn(t)
		f.answer = func(Question) bool { return false }
		f.azure.Change(func() { f.vaults[1].Secrets = tt.theirs() })
		if got, err := f.CompareValues(t.Context(), tt.vaults[0], tt.vaults[1]); got != nil || err != nil {
			t.Errorf("%s: got %+v, %v after a no", name, got, err)
		}
		if !reflect.DeepEqual(f.questions, []Question{tt.want}) {
			t.Errorf("%s: asked %+v, want %+v", name, f.questions, tt.want)
		}
	}
}

// Before the yes, and after a no, Strongroom has looked at the lists of both
// vaults and at nothing else. The yes is for the secrets that the question was
// about: what a vault gets meanwhile is not read.
func TestCompareValuesReadNothingBeforeTheYes(t *testing.T) {
	f := signedIn(t)
	apart(f)
	onlyTheLists := func(when string) {
		t.Helper()
		for _, vault := range []string{"payments-prod", "payments-dev"} {
			if asked := f.asksFor(vault); len(asked) == 0 || slices.ContainsFunc(asked, func(r string) bool { return r != "GET "+vault+" /secrets" }) {
				t.Errorf("%s: %s was asked for %q", when, vault, asked)
			}
		}
	}
	f.answer = func(Question) bool {
		onlyTheLists("at the question")
		return false
	}
	if got, err := f.CompareValues(t.Context(), "payments-prod", "payments-dev"); got != nil || err != nil || len(f.questions) != 1 {
		t.Fatalf("got %+v, %v after %+v", got, err, f.questions)
	}
	onlyTheLists("after a no")

	var before int
	f.answer = func(q Question) bool {
		if q.Title != "Compare the values of 4 secrets?" {
			t.Errorf("asked %+v", q)
		}
		f.azure.Change(func() { f.vaults[1].Secrets = append(f.vaults[1].Secrets, twin(6, nil)) })
		before = len(f.azure.Requests())
		return true
	}
	got, err := f.CompareValues(t.Context(), "payments-prod", "payments-dev")
	if err != nil || got == nil || verdicts(got)["api-key-06"] != "" || verdicts(got)["api-key-04"] != Different {
		t.Fatalf("got %+v, %v", got, err)
	}
	// After the yes it asks for the values of these four, and for nothing else.
	if after := f.azure.Requests()[before:]; len(after) != 8 || slices.ContainsFunc(after, func(r string) bool { return !strings.HasSuffix(r, "/") || strings.Contains(r, "api-key-06") }) {
		t.Errorf("after a yes: asked for %q", after)
	}

	// A yes does not count once the window has given up.
	f = signedIn(t)
	apart(f)
	ctx, cancel := context.WithCancel(t.Context())
	f.answer = func(Question) bool { cancel(); return true }
	if got, err := f.CompareValues(ctx, "payments-prod", "payments-dev"); got != nil || len(f.questions) != 1 || len(f.values()) != 0 {
		t.Errorf("got %+v, %v, read %q", got, err, f.values())
	}
}

// If Azure refuses a value, the reading stops there. The window hears which
// vault it was and which secret, and nothing about the values of those that
// were not compared. Whatever a vault has answered, the window does not get to
// see a value.
func TestCompareValuesThatStop(t *testing.T) {
	const refusal = `{"error":{"code":"Forbidden","message":"not this one","innererror":{"code":"ForbiddenByRbac"}},"value":"hunter2"}`
	told := func(first, second Verdict) map[string]Verdict {
		return map[string]Verdict{
			"api-key-00": first, "api-key-01": second, "api-key-02": Off, "api-key-03": "", "api-key-04": "", "api-key-05": Off,
			"api-key-06": "", "only-dev": "", "tls": Private,
		}
	}
	for name, tt := range map[string]struct {
		vault  string
		status int
		want   azure.Reason
	}{
		"refused by the first vault":  {"payments-prod", http.StatusForbidden, azure.NoRole},
		"refused by the other vault":  {"payments-dev", http.StatusForbidden, azure.NoRole},
		"an answer that is no secret": {"payments-dev", http.StatusCreated, azure.Intercepted},
	} {
		f := signedIn(t)
		apart(f)
		f.azure.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if !strings.HasPrefix(r.URL.Hostname(), tt.vault+".") || r.URL.Path != "/secrets/api-key-01/" || r.Header.Get("Authorization") == "" {
				return false
			}
			w.WriteHeader(tt.status)
			_, _ = w.Write([]byte(refusal))
			return true
		}
		got, err := f.CompareValues(t.Context(), "Payments-Prod", "Payments-Dev")
		if err != nil || got == nil || got.Problem == nil || got.Problem.Reason != tt.want || got.Failed != "api-key-01" || got.Vault != tt.vault {
			t.Fatalf("%s: got %+v, %v", name, got, err)
		}
		if said := verdicts(got); !reflect.DeepEqual(said, told(Same, "")) {
			t.Errorf("%s: got %v", name, said)
		}
		if text, err := json.Marshal(got); err != nil || strings.Contains(string(text), "hunter2") || strings.Contains(string(text), "value 0") {
			t.Errorf("%s: the window gets %s, %v", name, text, err)
		}
		if read := f.values(); len(read) < 3 || len(read) > 4 || slices.ContainsFunc(read, func(r string) bool { return strings.Contains(r, "api-key-03") || strings.Contains(r, "api-key-04") }) {
			t.Errorf("%s: read %q", name, read)
		}
	}

	// Nothing goes on for somebody who has turned to something else, and that is
	// not the trouble of any vault.
	for name, leave := range map[string]func(*fixture){
		"signed out":        func(f *fixture) { f.SignOut(t.Context()) },
		"in another tenant": func(f *fixture) { _, _ = f.SwitchTenant(t.Context(), string(other)) },
	} {
		f := signedIn(t)
		apart(f)
		f.azure.Intercept = func(_ http.ResponseWriter, r *http.Request) bool {
			if strings.HasPrefix(r.URL.Hostname(), "payments-dev.") && r.URL.Path == "/secrets/api-key-01/" {
				leave(f)
			}
			return false
		}
		got, err := f.CompareValues(t.Context(), "payments-prod", "payments-dev")
		if err != nil || got == nil || got.Problem == nil || got.Problem.Message != errMeanwhile.Error() || got.Failed != "" || got.Vault != "" {
			t.Fatalf("%s: got %+v, %v", name, got, err)
		}
		if said := verdicts(got); !reflect.DeepEqual(said, told(Same, Different)) {
			t.Errorf("%s: got %v", name, said)
		}
		if read := f.values(); len(read) != 4 {
			t.Errorf("%s: read %q", name, read)
		}
	}

	// The window can give up on it like on anything that only reads.
	f := signedIn(t)
	apart(f)
	ctx, cancel := context.WithCancel(t.Context())
	f.azure.Intercept = func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/secrets/api-key-01/" {
			cancel()
		}
		return false
	}
	if got, err := f.CompareValues(ctx, "payments-prod", "payments-dev"); got != nil || err == nil {
		t.Errorf("given up: got %+v, %v", got, err)
	}
	if read := f.values(); len(read) > 4 || slices.ContainsFunc(read, func(r string) bool { return strings.Contains(r, "api-key-03") }) {
		t.Errorf("given up: read %q", read)
	}
}

// A yes that has no value, or that is about another secret, is no answer to a
// reading. Two of those would be "the same", and one would be "different". The
// reading stops there with the vault's name, the secret is not compared, and
// the window gets none of what has come back.
func TestCompareValuesWithoutAValue(t *testing.T) {
	const fixed = "what came back for api-key-03 is not a secret as Azure sends it"
	for name, body := range map[string]string{
		"not a word":           ``,
		"nothing in it":        `{}`,
		"a value that is null": `{"value":null}`,
		"about another secret": `{"id":"https://payments-prod.vault.azure.net/secrets/elsewhere/` + versionA + `","value":"hunter2"}`,
		"broken":               `{"value":"hunter2" secret}`,
	} {
		for _, from := range []string{"payments-prod", "payments-dev", ""} {
			f := signedIn(t)
			apart(f)
			f.azure.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path != "/secrets/api-key-03/" || r.Header.Get("Authorization") == "" || !strings.HasPrefix(r.URL.Hostname(), from) {
					return false
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(body))
				return true
			}
			got, err := f.CompareValues(t.Context(), "payments-prod", "payments-dev")
			if err != nil || got == nil || got.Problem == nil {
				t.Fatalf("%s from %q: got %+v, %v", name, from, got, err)
			}
			if p := got.Problem; p.Reason != azure.Intercepted || p.Message != fixed || got.Failed != "api-key-03" || got.Vault != cmp.Or(from, "payments-prod") {
				t.Errorf("%s from %q: got %+v for %s in %s", name, from, p, got.Failed, got.Vault)
			}
			if said, want := verdicts(got), (map[string]Verdict{
				"api-key-00": Same, "api-key-01": Different, "api-key-02": Off, "api-key-03": "", "api-key-04": "", "api-key-05": Off,
				"api-key-06": "", "only-dev": "", "tls": Private,
			}); !reflect.DeepEqual(said, want) {
				t.Errorf("%s from %q: got %v", name, from, said)
			}
			if text, err := json.Marshal(got); err != nil || strings.Contains(string(text), "hunter2") || strings.Contains(string(text), "secret}") {
				t.Errorf("%s from %q: the window gets %s, %v", name, from, text, err)
			}
		}
	}
}

// A secret can be switched off or deleted while the values are read. Its row
// says so, as it would have if that had happened before, and the others are
// compared.
func TestCompareValuesOfSecretsThatChangeMeanwhile(t *testing.T) {
	f := signedIn(t)
	apart(f)
	var once bool
	f.azure.Intercept = func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/secrets/api-key-00/" && !once {
			once = true
			prod, dev := f.vaults[0], f.vaults[1] // the fake is locked while it asks
			dev.Secrets[1].Versions[0].Disabled = true
			prod.Secrets = slices.Delete(prod.Secrets, 3, 4)
		}
		return false
	}
	got, err := f.CompareValues(t.Context(), "payments-prod", "payments-dev")
	if err != nil || got == nil || got.Problem != nil || got.Failed != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
	said := verdicts(got)
	if said["api-key-00"] != Same || said["api-key-01"] != Off || said["api-key-03"] != Gone || said["api-key-04"] != Different {
		t.Errorf("got %v", said)
	}
}

// What both lists call a plain secret can belong to a certificate by the time
// it is read, and hold its private key then. Only the answer to the reading
// says so. Go has read it by then, and does not compare it: the row says what
// it is, as it would have if the list had known.
func TestCompareValuesOfWhatIsACertificatesMeanwhile(t *testing.T) {
	f := signedIn(t)
	apart(f)
	f.answer = func(Question) bool {
		f.azure.Change(func() {
			f.vaults[0].Secrets[0].Versions[1].Managed = true // api-key-00, whose values are the same
			f.vaults[1].Secrets[4].Versions[0].Managed = true // api-key-04, whose values differ
		})
		return true
	}
	got, err := f.CompareValues(t.Context(), "payments-prod", "payments-dev")
	if err != nil || got == nil || got.Problem != nil || got.Failed != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if said, want := verdicts(got), (map[string]Verdict{
		"api-key-00": Private, "api-key-01": Different, "api-key-02": Off, "api-key-03": Same, "api-key-04": Private, "api-key-05": Off,
		"api-key-06": "", "only-dev": "", "tls": Private,
	}); !reflect.DeepEqual(said, want) {
		t.Errorf("got %v", said)
	}
}

// The window can ask how far it is. One comparison runs at a time, so that the
// answer is about that one.
func TestCompareValuesSayHowFarTheyAre(t *testing.T) {
	f := signedIn(t)
	ctx := t.Context()
	apart(f)
	if got := f.Comparing(); got != (Progress{}) {
		t.Errorf("before: got %+v", got)
	}
	var during []Progress
	// Until the yes, nothing is read.
	f.answer = func(Question) bool {
		during = append(during, f.Comparing())
		f.answer = nil
		if got, err := f.CompareValues(ctx, "payments-prod", "payments-dev"); got != nil || err == nil || !strings.Contains(err.Error(), "already comparing") {
			t.Errorf("a second one: got %+v, %v", got, err)
		}
		return true
	}
	f.azure.Intercept = func(_ http.ResponseWriter, r *http.Request) bool {
		if strings.HasPrefix(r.URL.Hostname(), "payments-prod.") && strings.HasPrefix(r.URL.Path, "/secrets/") && strings.HasSuffix(r.URL.Path, "/") {
			during = append(during, f.Comparing())
		}
		return false
	}
	if got, err := f.CompareValues(ctx, "payments-prod", "payments-dev"); err != nil || got == nil || len(f.questions) != 1 {
		t.Fatalf("got %+v, %v, asked %+v", got, err, f.questions)
	}
	if !slices.Equal(during, []Progress{{}, {Done: 0, Of: 4}, {Done: 1, Of: 4}, {Done: 2, Of: 4}, {Done: 3, Of: 4}}) {
		t.Errorf("it said %+v", during)
	}
	// Once it is over, there is nothing to tell of it: the window would take that
	// for the progress of the next one.
	if got := f.Comparing(); got != (Progress{}) {
		t.Errorf("after: got %+v", got)
	}
	// The next one starts at nothing, and nobody who is signed out is told anything.
	f.answer = func(Question) bool {
		during = append(during, f.Comparing())
		return false
	}
	if got, err := f.CompareValues(ctx, "payments-prod", "payments-dev"); got != nil || err != nil || during[5] != (Progress{}) {
		t.Errorf("the next one: got %+v, %v, at %+v", got, err, during[5:])
	}
	f.SignOut(ctx)
	if got := f.Comparing(); got != (Progress{}) {
		t.Errorf("signed out: got %+v", got)
	}
}

// Two values are the same if every byte is, and only then.
func TestSame(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"hunter2", "hunter2", true},
		{"", "", true},
		{"hunter2", "hunter3", false},
		{"hunter2", "Hunter2", false},
		{"hunter2", "hunter2\n", false},
		{"hunter2", "hunter", false},
		{"hunter2", "", false},
		{"", "hunter2", false},
		{"pässword", "pässword", true},
		{"pässword", "password", false},
		{strings.Repeat("a", 25000), strings.Repeat("a", 25000), true},
		{strings.Repeat("a", 25000), strings.Repeat("a", 24999) + "b", false},
	} {
		if got := same(tt.a, tt.b); got != tt.want {
			t.Errorf("%d and %d characters: got %v, want %v", len(tt.a), len(tt.b), got, tt.want)
		}
	}
}
