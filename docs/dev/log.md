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
| 2026-12-16 | 3 | Strongroom runs `az` itself instead of using the SDK's CLI credential | The SDK goes through a shell, needs the whole app's PATH changed, and would flash a console window on Windows for each token | `internal/auth/cli.go` | tested with fake `az` scripts. Needs a check with a real one |
| 2026-12-16 | 3 | One HTTP client, limited to Azure's addresses | Control L6 in one place. A redirect or forged vault address has nowhere to go | `internal/egress` | done |
| 2026-12-16 | 3 | "Sign-in required" errors carry the exact request that failed | If only Key Vault asks for MFA, signing in for Azure management again would loop forever | `TestBrowserSignInAnswersAChallenge` | done |
| 2026-12-16 | 3 | Signing out cancels and waits for token requests before deleting | A refresh that finished later would write its tokens back to the store | `TestSignOutWaitsForWritesInProgress` | done |
| 2026-12-16 | 3 | Observed: the SDK reports every silent failure as "authentication required", even without a network | Being offline would look like being signed out | `TestOutagesAreNotSignedOut` | the last network error is reported instead |
| 2026-12-16 | 3 | Browser sign-in is tested with the real SDK against a fake login server and a fake browser | Deleting tokens depends on storage names private to the SDK, so an update could break it unnoticed | `internal/auth/browser_test.go` | passes on macOS and Linux |
| 2026-12-16 | 3 | Observed: breaking 17 security-critical lines one by one, 4 went unnoticed and 2 did not compile | Passing tests prove nothing unless they can fail | mutation run | tests strengthened, all 17 caught |
| 2026-12-16 | 3 | Go 1.27.5 is the minimum | 1.27.3 had 6 known vulnerabilities in standard library code the app uses | govulncheck | 0 left |
| 2026-12-16 | 3 | The sign-in check with a real account moves to the first usable app | The Azure CLI does the same with the same client ID, so the risk is low, and the owner is asked once instead of twice | `progress.md` | open |
| 2026-12-16 | 4 | The fake Azure works at the HTTP level, with the sign-in handshake and Azure's error messages | Tests and the demo run the real client code. SDK fakes skip the handshake and cannot return Key Vault's inner error codes | `internal/fakeazure` | done |
| 2026-12-16 | 4 | Observed: Microsoft retires all Key Vault management APIs older than 2026-02-01 on 2027-02-27 | Our SDK uses 2026-05-15. The C# app's `Azure.ResourceManager.KeyVault` 1.3.3 is older and may stop working then (not checked) | Microsoft Learn, "Plan for Azure RBAC as the default" | change vaults only with PATCH: creating with the new API switches access policies off by default |
| 2026-12-16 | 4 | Observed: people with only data roles, such as Key Vault Secrets User, cannot see the vault in any list | That role has no management permissions, and it is the one teams usually hand out | Microsoft Learn, built-in roles | planned: open a vault by name |
| 2026-12-16 | 4 | The vault query follows Microsoft's samples | It cannot run here without an Azure account | `vaultQuery` in `internal/azure/azure.go` | check on a real tenant in step 8 |
| 2026-12-16 | 4 | Items arrive page by page | Key Vault returns 25 at a time, so a vault with 1,000 secrets needs 40 requests in a row | `TestItemsArriveInPages` | done |
| 2026-12-16 | 4 | Observed: breaking 17 critical lines one by one | Same check as in step 3 | mutation run | all 17 caught |
