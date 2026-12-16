// Package search filters vaults and vault items by a query.
package search

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode/utf8"
)

type Options struct {
	Regex         bool `json:"regex"`
	CaseSensitive bool `json:"caseSensitive"`
}

// Find returns the positions of the items that match. An item is given as the
// texts to search in.
//
// By default the query is split on spaces and every term must appear somewhere
// in the item. If no item matches, small typos are forgiven. In regex mode the
// pattern must match at least one of an item's texts.
func Find(items [][]string, query string, o Options) ([]int, error) {
	query = strings.TrimSpace(query)
	if o.Regex {
		re, err := pattern(query, o.CaseSensitive)
		if err != nil {
			return nil, err
		}
		return where(items, func(texts []string) bool { return query == "" || slices.ContainsFunc(texts, re.MatchString) }), nil
	}

	if !o.CaseSensitive {
		query = strings.ToLower(query)
	}
	terms := strings.Fields(query)
	every := func(contains func(text, term string) bool) func([]string) bool {
		return func(texts []string) bool {
			all := strings.Join(texts, " ")
			if !o.CaseSensitive {
				all = strings.ToLower(all)
			}
			return !slices.ContainsFunc(terms, func(term string) bool { return !contains(all, term) })
		}
	}
	found := where(items, every(strings.Contains))
	// Forgiving typos would also forgive the wrong case, so not if case matters.
	if len(found) == 0 && !o.CaseSensitive {
		found = where(items, every(func(text, term string) bool { return strings.Contains(text, term) || fuzzyContains(text, term) }))
	}
	return found, nil
}

func where(items [][]string, match func([]string) bool) []int {
	found := []int{}
	for i, texts := range items {
		if match(texts) {
			found = append(found, i)
		}
	}
	return found
}

func pattern(query string, caseSensitive bool) (*regexp.Regexp, error) {
	re, err := regexp.Compile(query)
	if bad := (*syntax.Error)(nil); errors.As(err, &bad) {
		return nil, fmt.Errorf("%s: `%s`", bad.Code, bad.Expr)
	}
	if err != nil || caseSensitive {
		return re, err
	}
	return regexp.Compile("(?i)" + query)
}

// fuzzyContains reports whether any word in text is within a typo or two of term.
func fuzzyContains(text, term string) bool {
	n := utf8.RuneCountInString(term)
	if n < 3 {
		return false
	}
	maxDistance := 2
	if n <= 4 {
		maxDistance = 1
	}
	words := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("-_. /:", r) })
	for _, w := range words {
		if abs(utf8.RuneCountInString(w)-n) <= maxDistance && levenshtein([]rune(w), []rune(term)) <= maxDistance {
			return true
		}
	}
	return false
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(curr[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
