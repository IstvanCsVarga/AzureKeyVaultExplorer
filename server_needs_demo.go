//go:build server && !demo

package main

// With the server tag, Wails hands the app to every program on the computer, or
// on the network. So it may only serve made-up vaults, and this does not compile.
var _ = the_server_tag_needs_the_demo_tag
