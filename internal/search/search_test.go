package search

import (
	"slices"
	"testing"
)

type item struct {
	name, contentType string
	tags              map[string]string
}

func (i item) texts() []string {
	t := []string{i.name, i.contentType}
	for k, v := range i.tags {
		t = append(t, k, v)
	}
	return t
}

var sample = []item{
	{"account-svc-release-2-kafka-bootstrap", "application/json", map[string]string{"env": "prod"}},
	{"db-connection-string-primary", "text/plain", map[string]string{"env": "staging"}},
	{"api-key-external-partner", "application/json", nil},
	{"certificate-thumbprint-auth", "text/plain", map[string]string{"file-encoding": "utf-8"}},
	{"kafka-consumer-group-id", "application/json", map[string]string{"team": "platform"}},
}

func TestMatch(t *testing.T) {
	const (
		account = "account-svc-release-2-kafka-bootstrap"
		db      = "db-connection-string-primary"
		api     = "api-key-external-partner"
		cert    = "certificate-thumbprint-auth"
		group   = "kafka-consumer-group-id"
	)
	tests := []struct {
		name, query string
		opts        Options
		want        []string
	}{
		{"empty query returns all", "", Options{}, []string{account, db, api, cert, group}},
		{"blank query returns all", "   ", Options{}, []string{account, db, api, cert, group}},
		{"substring ignores case", "KAFKA", Options{}, []string{account, group}},
		{"case sensitive miss", "Kafka", Options{CaseSensitive: true}, nil},
		{"case sensitive hit", "kafka", Options{CaseSensitive: true}, []string{account, group}},
		{"every term must match", "kafka group", Options{}, []string{group}},
		{"terms match across fields", "kafka platform", Options{}, []string{group}},
		{"matches tags", "platform", Options{}, []string{group}},
		{"matches content type", "text/plain", Options{}, []string{db, cert}},
		{"no tags is fine", "external", Options{}, []string{api}},
		{"one typo in a short term", "kfka", Options{}, []string{account, group}},
		{"two typos in a longer term", "boostrp", Options{}, []string{account}},
		{"three typos is too many", "bostrp", Options{}, nil},
		{"two letters are never fuzzy", "zb", Options{}, nil},
		{"regex simple", "kafka.*bootstrap", Options{Regex: true}, []string{account}},
		{"regex anchor", "^api-", Options{Regex: true}, []string{api}},
		{"regex character class", "release-[0-9]", Options{Regex: true}, []string{account}},
		{"regex ignores case", "^Account", Options{Regex: true}, []string{account}},
		{"regex case sensitive", "^Account", Options{Regex: true, CaseSensitive: true}, nil},
		{"regex anchors apply to each tag", "^prod$", Options{Regex: true}, []string{account}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			match, err := Compile(tt.query, tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, i := range sample {
				if match(i.texts()...) {
					got = append(got, i.name)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("query %q: got %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}

// The old app showed an empty list for a broken pattern, which looked like
// "no results". Callers need to tell the two apart.
func TestInvalidRegexIsAnError(t *testing.T) {
	if _, err := Compile("[invalid(", Options{Regex: true}); err == nil {
		t.Fatal("expected an error")
	}
}
