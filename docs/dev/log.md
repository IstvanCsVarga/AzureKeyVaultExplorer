# Decision log

One row per decision or observation, oldest first. Rows are never edited. A wrong call gets a new row.

| Date | Step | What | Why | Evidence | Result |
|---|---|---|---|---|---|
| 2026-12-16 | plan | Go desktop app on Wails v3.1.0 with React | The owner wants a GUI. Wails v3 has been stable since October, and React is what most contributors know | `go.mod` | window opens, 10 MB bundle against 66 MB for the C# app |
| 2026-12-16 | plan | Azure code stays free of Wails imports | Wails v3 is only seven weeks old, so it must stay replaceable | `internal/` | holds so far |
| 2026-12-16 | 1 | Minimum macOS is 13 | Go 1.27 no longer targets 12 | linker warning at 12.0 | set in `build/darwin` |
| 2026-12-16 | 2 | Case-sensitive search is exact, without typo tolerance | Typo tolerance counts a wrong capital as a typo, so "Kafka" matched "kafka". The C# app has the same flaw, and its own test for it should fail | `internal/search/search_test.go` | fixed here |
| 2026-12-16 | 2 | Invalid regex is an error, not an empty list | An empty list looks like "no results" | `TestInvalidRegexIsAnError` | done |
| 2026-12-16 | 2 | Clipboard auto-clear leaves newer content alone | The C# app wiped whatever was on the clipboard | `internal/clipboard` tests | done, race detector clean |
| 2026-12-16 | security | npm packages must be a week old and cannot run install scripts | Four packages from the first install were under a week old, one of them a day | `frontend/.npmrc` | reinstalled, 0 known vulnerabilities |
| 2026-12-16 | security | Observed: Wails logs every call's arguments and result at debug level | Secret values would end up in logs | `messageprocessor_call.go:131` in Wails v3.1.0 | control L2 |
| 2026-12-16 | security | Observed: Wails lets any script in the window read the clipboard and open URLs | One script injection would be enough to leak a copied secret | `messageprocessor.go` in Wails v3.1.0 | control W3: refuse those calls in middleware, which runs first |
| 2026-12-16 | security | Observed: Wails can build the app as an unauthenticated HTTP server | Useful for testing the UI, dangerous with a real vault | `application_server.go` in Wails v3.1.0 | control R1: demo data only, enforced at compile time |
