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

// maxQuery keeps a pasted text from taking seconds to search for.
const maxQuery = 256

// Find returns the positions of the items that match. An item is given as the
// texts to search in.
//
// By default the query is split on spaces and every term must appear somewhere
// in the item. If no item matches, small typos are forgiven. In regex mode the
// pattern must match at least one of an item's texts.
func Find(items [][]string, query string, o Options) ([]int, error) {
	if len(query) > maxQuery {
		return nil, fmt.Errorf("that is too long, search for at most %d characters", maxQuery)
	}
	if o.Regex {
		re, err := pattern(query, o.CaseSensitive)
		if err != nil {
			return nil, err
		}
		blank := strings.TrimSpace(query) == ""
		return where(items, func(texts []string) bool { return blank || slices.ContainsFunc(texts, re.MatchString) }), nil
	}

	whole := func(texts []string) string { return strings.Join(texts, " ") }
	if !o.CaseSensitive {
		query = strings.ToLower(query)
		whole = func(texts []string) string { return strings.ToLower(strings.Join(texts, " ")) }
	}
	terms := strings.Fields(query)
	found := where(items, func(texts []string) bool {
		text := whole(texts)
		return !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(text, term) })
	})
	// Forgiving typos would also forgive the wrong case, so not if case matters.
	if len(found) > 0 || o.CaseSensitive {
		return found, nil
	}
	terms = words(query)
	return where(items, func(texts []string) bool {
		text := whole(texts)
		among := words(text)
		return !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(text, term) && !resembles(among, term) })
	}), nil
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

// words splits where names usually have a delimiter.
func words(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("-_. /:", r) })
}

// resembles reports whether any of the words is within a typo or two of term.
func resembles(words []string, term string) bool {
	n := utf8.RuneCountInString(term)
	if n < 3 {
		return false
	}
	maxDistance := 2
	if n <= 4 {
		maxDistance = 1
	}
	return slices.ContainsFunc(words, func(w string) bool {
		return abs(utf8.RuneCountInString(w)-n) <= maxDistance && levenshtein([]rune(w), []rune(term)) <= maxDistance
	})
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
