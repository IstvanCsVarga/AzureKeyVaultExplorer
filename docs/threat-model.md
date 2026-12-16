# Threat model

Strongroom reads secrets and holds tokens that can act as the signed-in user across Azure. This page lists what could go wrong, what stops it, and how we know. A control counts as done only when a test or a recorded run proves it.

## What we protect

1. Secret values and private keys.
2. Access and refresh tokens. These are worth more than any single secret, because they reach everything the user's Azure account reaches.
3. Whatever lands on the clipboard.
4. Vault metadata: names, tags, resource IDs.

## Who we defend against

| | Attacker | Example |
|---|---|---|
| A | Someone who controls text the app displays | A secret, tag or tenant named `<img onerror=...>` |
| B | A website open in the user's browser | A page that posts to a port on localhost |
| C | Someone on the network | A hostile proxy or DNS |
| D | Whoever sees leftovers | Clipboard history, synced clipboards, logs, exported files |
| E | A hijacked dependency or build step | A malicious npm or GitHub Action release |
| F | Someone who swaps the download | A modified app on a mirror |

Out of scope: malware already running as the same user, administrators of the machine, someone at an unlocked computer, and flaws in Azure itself.

## Controls

Status is **done** (with proof), **partial**, or **planned**.

### The window

The window is a web view. Treat it as the least trusted part of the app: it renders text that other people wrote.

| ID | Control | Against | Status |
|---|---|---|---|
| W1 | Text is always escaped. No raw HTML anywhere in the frontend | A | planned |
| W2 | A content security policy allows only the app's own files: no inline scripts, no outside connections | A | planned |
| W3 | The window may call only the app's own service, events and window controls. Wails' clipboard, browser, dialog and application calls are refused in Go | A | planned |
| W4 | The window sends names, never URLs or file paths. Go checks each name and builds the address itself | A | partial: `TestNamesAreChecked`. File paths come with exports |
| W5 | The window cannot navigate away from the app | A | planned |
| W6 | Developer tools are not compiled into release builds | A, D | planned |
| W7 | A secret value reaches the window only on Reveal. It is hidden again after a while and when the selection changes | A, D | planned |
| W8 | Autofill, spellcheck and autocorrect are off for secret fields | D | planned |

### Sign-in and tokens

| ID | Control | Against | Status |
|---|---|---|---|
| S1 | Tokens never leave Go | A | planned |
| S2 | Browser sign-in tokens are stored only in the operating system's protected store. If there is none, they stay in memory | D | done: `TestBrowserResume`, run on macOS and Linux. Windows in CI (R4) |
| S3 | Signing out deletes the stored tokens | D | done: `TestSignOut`, `TestSignOutDuringARefresh`, `TestSignOutWaitsForWritesInProgress` |
| S4 | A browser opens only when the user asks to sign in | B | partial: token requests never open one (`TestExpiredSignIn`). The app has to keep to it |
| S5 | Vault addresses must be HTTPS and belong to Key Vault, and the SDK's check that a vault's sign-in challenge matches its domain stays on. A vault's token never follows a link or redirect away from it | A, C | done: `TestForgedChallengeGetsNoToken`, `TestNamesAreChecked`, `TestListsStayWhereTheyAre`, `TestRedirectsAreNotFollowed` |
| S5a | Nothing outside the app picks the login page: the `AZURE_AUTHORITY_HOST` variable is ignored | A | done: `TestBrowserSignIn` |
| S6 | Tenant IDs are checked before they reach a command line | A | done: `TestParseTenantID`, `TestSessionsStayInTheirTenant`. `az` runs without a shell |

### Changes to Azure

| ID | Control | Against | Status |
|---|---|---|---|
| C1 | Granting access and opening the firewall are confirmed in a native dialog that Go shows, so a script in the window cannot skip it | A | planned |
| C2 | Adding an IP address keeps every existing firewall rule | mistakes | planned |
| C3 | "Grant myself access" assigns read roles only | mistakes | planned |

### Leftovers

| ID | Control | Against | Status |
|---|---|---|---|
| L1 | Copied secrets are marked as sensitive so clipboard managers skip them, are not synced to other devices, and are cleared after a timeout and on quit | D | partial: timed clearing is tested |
| L2 | Wails logs every call with its arguments and result at debug level. Strongroom never enables that level | D | planned |
| L3 | Exports go to a place the user picks in a native dialog, readable only by them | D | planned |
| L4 | The settings file holds no secrets and is readable only by the user | D | done: `internal/store` tests |
| L5 | Error messages carry no tokens or secret values | D | partial: secrets print as "(secret)" and cannot become JSON by accident (`TestValuesDoNotPrint`, `TestErrorsDoNotQuoteTheSecret`); neither `az` output nor answers of the login server are quoted (`TestCLIOutputIsNeverRepeated`, `TestBrowserSignInFails`); the window only gets sorted errors (`TestEveryErrorIsMadeForTheWindow`). Exports are still to come |
| L6 | No telemetry. The app talks to `login.microsoftonline.com`, `management.azure.com` and `*.vault.azure.net`, and nothing else | C | partial: `internal/egress` refuses every other address and follows no redirects. The app has to use it for everything |

### Development and release

| ID | Control | Against | Status |
|---|---|---|---|
| R1 | Wails can serve the app over HTTP for testing. That build compiles only with demo data, so it can never expose a real vault | B | planned |
| R2 | Go and npm dependencies are locked with checksums. npm versions must be a week old and may not run install scripts | E | done: `frontend/.npmrc`, `go.sum` |
| R3 | GitHub Actions are pinned to commits and get read-only tokens unless a job needs more | E | planned |
| R3a | Builds require a Go version without known vulnerabilities | E | done: `go.mod`, checked with govulncheck |
| R4 | Every pull request runs vulnerability scans for Go and npm, and CodeQL | E | planned |
| R5 | Releases ship with checksums and signed build provenance | F | planned |

## Known limits

- **Sign-in can be disrupted, not hijacked.** While the browser is open, the sign-in library listens on a random local port. A website that finds the port can make the sign-in fail, but it cannot finish one: that needs a random value only the real login page receives.
- **Memory.** Go cannot reliably wipe a string. A value that was shown or copied can stay in the app's memory until it exits.
- **Token reach.** Browser sign-in uses the Azure CLI's public client ID, so its tokens can do whatever `az` could do for that user. Key Vault has no narrower option that works without an app registration.
- **Unsigned macOS builds.** Until the app is notarized, macOS cannot vouch for who built it. Checksums and provenance (R5) are the substitute.
- **Linux sign-in.** The SDK keeps its encryption key in the kernel keyring, so users sign in again after a reboot.
