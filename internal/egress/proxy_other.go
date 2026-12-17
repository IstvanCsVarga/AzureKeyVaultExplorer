//go:build !darwin && !windows

package egress

import "net/url"

// askSystem knows no proxy. Programs on Linux take it from the variables.
func askSystem(*url.URL) (*url.URL, error) { return nil, nil }
