// Package search filters vaults and vault items by a query.
package search

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type Options struct {
	Regex         bool `json:"regex"`
	CaseSensitive bool `json:"caseSensitive"`
}

// Matcher reports whether an item, given as its searchable texts, matches.
type Matcher func(texts ...string) bool

// Compile prepares a query. By default the query is split on spaces and every
// term must appear somewhere in the item, allowing for small typos. In regex
// mode the pattern must match at least one of the item's texts.
func Compile(query string, o Options) (Matcher, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return func(...string) bool { return true }, nil
	}
	if o.Regex {
		if !o.CaseSensitive {
			query = "(?i)" + query
		}
		re, err := regexp.Compile(query)
		if err != nil {
			return nil, err
		}
		return func(texts ...string) bool {
			for _, t := range texts {
				if re.MatchString(t) {
					return true
				}
			}
			return false
		}, nil
	}

	if !o.CaseSensitive {
		query = strings.ToLower(query)
	}
	terms := strings.Fields(query)
	return func(texts ...string) bool {
		all := strings.Join(texts, " ")
		if !o.CaseSensitive {
			all = strings.ToLower(all)
		}
		for _, term := range terms {
			// Typo tolerance would treat the wrong case as a typo, so it is
			// off when case matters.
			if !strings.Contains(all, term) && (o.CaseSensitive || !fuzzyContains(all, term)) {
				return false
			}
		}
		return true
	}, nil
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
