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
| W1 | Text is always escaped. No raw HTML anywhere in the frontend | A | done: "text from a vault is never markup" and "messages are never markup either" in `frontend/src/secrets.test.tsx` |
| W2 | A content security policy allows only the app's own files: no inline scripts, no outside connections, no text turned into markup or code | A | done: `TestPagesAreLockedDown`, `TestNothingLeavesTheWindow` on macOS and Linux |
| W2a | What gets past such a policy is switched off as well: WebRTC, early connections and name lookups | A | macOS and Linux done: `TestNothingLeavesTheWindow`; a name server saw lookups without this and none with it. Windows uses a browser argument that is not tested yet |
| W3 | The window may call only the app's own service. Wails' clipboard, browser, dialog, event and window calls are refused in Go | A | done: `TestTheWindowCallsOnlyTheService`, `TestOtherWailsAddressesAreClosed`, `TestNothingLeavesTheWindow` |
| W4 | The window sends names, never URLs or file paths. Go checks each name and builds the address itself | A | partial: `TestNamesAreChecked`. File paths come with exports |
| W5 | The window cannot navigate away from the app | A | macOS and Linux done: `TestNothingLeavesTheWindow`. Windows: the same test in CI |
| W6 | Developer tools are not compiled into release builds | A, D | partial: Wails leaves them out of builds with the `production` tag. To be checked on the packaged app |
| W7 | A secret value reaches the window only on Reveal. It is hidden again after a while and when the selection changes | A, D | done: hidden after 30 seconds, when another item, version or tab is chosen, and when the window is hidden, also if the value is still on its way: `frontend/src/secrets.test.tsx`, `TestTheAppInItsWindow` |
| W8 | Autofill, spellcheck and autocorrect are off for secret fields | D | done: "no field keeps or checks what is typed" in `frontend/src/secrets.test.tsx` |

### Sign-in and tokens

| ID | Control | Against | Status |
|---|---|---|---|
| S1 | Tokens never leave Go | A | done: the window has no call that returns one. `TestTheAppInItsWindow` uses the finished page and finds none in anything it receives |
| S2 | Browser sign-in tokens are stored only in the operating system's protected store. If there is none, they stay in memory | D | done: `TestBrowserResume`, run on macOS and Linux. Windows in CI (R4) |
| S3 | Signing out deletes the stored tokens. Only one copy of the app runs, so no other one can bring them back. What was under way then, such as a change of tenant or a copy, no longer counts | D | done: `TestSignOut`, `TestSignOutDuringARefresh`, `TestSignOutWaitsForWritesInProgress`, `TestTheLastWishCounts`, `TestStay`, `TestSigningOutEndsACopy`. On macOS and Linux a second copy ends and the first one comes forward |
| S4 | A browser opens only when the user asks to sign in | B | done: `TestExpiredSignIn`, `TestStart` |
| S5 | Vault addresses must be HTTPS and belong to Key Vault, and the SDK's check that a vault's sign-in challenge matches its domain stays on. A vault's token never follows a link or redirect away from it | A, C | done: `TestForgedChallengeGetsNoToken`, `TestNamesAreChecked`, `TestListsStayWhereTheyAre`, `TestRedirectsAreNotFollowed` |
| S5a | Nothing outside the app picks the login page: the `AZURE_AUTHORITY_HOST` variable is ignored | A | done: `TestBrowserSignIn` |
| S6 | `az` only gets plain letters, digits and `._:/-` as arguments. On Windows it is a batch file, so a shell reads them, and vaults and tenants choose some of them | A, C | done: `TestCLIOnlyGetsPlainArguments`, `TestVaultsCannotRunCommands`, `TestParseTenantID` |
| S7 | Text that comes back through the browser is never shown, because any website can send some to the sign-in port | B | done: `TestBrowserSignInFails` |
| S8 | The account on display is the one in use, also after `az login` as someone else | mistakes | done: `TestSessionNoticesAnotherUser`, `TestAnotherUserInTheAzureCLI` |

### Changes to Azure

| ID | Control | Against | Status |
|---|---|---|---|
| C1 | Granting access and opening the firewall are confirmed in a native dialog that Go shows, so a script in the window cannot skip it | A | planned |
| C2 | Adding an IP address keeps every existing firewall rule | mistakes | planned |
| C3 | "Grant myself access" assigns read roles only | mistakes | planned |

### Leftovers

| ID | Control | Against | Status |
|---|---|---|---|
| L1 | Copied secrets are marked as sensitive so clipboard managers skip them, are not synced to other devices, and are cleared after a timeout, which goes on while the computer sleeps, and on quit. Where Strongroom could not clear a secret again, it does not copy it | D | done: `TestSecretsAreMarkedOnTheClipboard`, `TestClearLeavesLaterCopiesAlone`, `TestClipboardInUse`, `TestASecretStaysAwayAfterQuitting`, `TestTimeAsleepCounts`, `TestNothingLeavesTheWindow`. On Linux this takes a clipboard of our own, because GTK's can neither carry the mark nor be cleared in the background: `internal/clipboard/linux` |
| L1a | Copying does not bring a secret into the window. A part of a shown secret is copied by Go as well, and only if the secret contains it. Of several copies, the last one wins | D, mistakes | done: `TestCopyNeverShowsTheValue`, `TestCopyAPart`, `TestTheLastCopyWins`, `frontend/src/secrets.test.tsx` |
| L1b | The browser never hands out a shown secret by itself. Copying a selection that touches it goes through Go, wherever the selection starts and from the moment the value appears. Nothing can be dragged out of the window. On Linux a selection is not offered for pasting with the middle button, and on macOS neither Services nor Writing Tools nor Look Up get what is selected or typed | D | done: "copying a shown secret by hand goes through the app", "the browser cannot copy a value in the moment it appears either" and "nothing can be dragged out of the window or looked up ..." in `frontend/src/secrets.test.tsx`, `TestTheAppInItsWindow` on macOS, X11 and GNOME |
| L1c | The window says what is on the clipboard: the secret's name and vault, if it is only a part or an older version, an earlier secret that is still there after a copy that failed, and one that could not be cleared in time. It stops saying so once something else has been copied | mistakes | done: `frontend/src/secrets.test.tsx`, `TestHolds` |
| L2 | Wails logs every call with its arguments and result at debug level. Strongroom never enables that level | D | done: `TestNothingLeavesTheWindow` looks for a revealed secret in the log |
| L3 | Exports go to a place the user picks in a native dialog, readable only by them | D | planned |
| L4 | The settings file holds no secrets and is readable only by the user | D | done: `TestUpdatePersists`, `TestSavingLeavesOneFile` |
| L5 | Error messages carry no tokens or secret values | D | partial: secrets print as "(secret)" and cannot become JSON by accident (`TestValuesDoNotPrint`, `TestErrorsDoNotQuoteTheSecret`); neither `az` output nor answers of the login server are quoted (`TestCLIOutputIsNeverRepeated`, `TestBrowserSignInFails`); the window only gets sorted errors (`TestEveryErrorIsMadeForTheWindow`). Exports are still to come |
| L6 | No telemetry. The app talks to `login.microsoftonline.com`, `management.azure.com` and `*.vault.azure.net`, and nothing else | C | partial: `internal/egress` refuses every other address and follows no redirects. The app has to use it for everything |

### Development and release

| ID | Control | Against | Status |
|---|---|---|---|
| R1 | Wails can serve the app over HTTP for testing. That build compiles only with demo data, so it can never expose a real vault | B | done: `TestServerModeNeedsTheDemo` |
| R2 | Go and npm dependencies are locked with checksums. npm versions must be a week old and may not run install scripts | E | partial: `frontend/.npmrc`, `go.sum`. npm only checks the age when someone changes a version, not when it installs from the lock file, so CI has to |
| R3 | GitHub Actions are pinned to commits and get read-only tokens unless a job needs more | E | planned |
| R3a | Builds require a Go version without known vulnerabilities | E | done: `go.mod`, checked with govulncheck |
| R4 | Every pull request runs vulnerability scans for Go and npm, and CodeQL | E | planned |
| R5 | Releases ship with checksums and signed build provenance | F | planned |

## Known limits

- **Sign-in can be disrupted, not hijacked.** While the browser is open, the sign-in library listens on a random local port. A website that finds the port can make the sign-in fail, but it cannot finish one: that needs a random value only the real login page receives.
- **Crashes.** If the app crashes or is forced to quit, a copied secret stays on the clipboard until something else is copied.
- **Full disk.** The measures of W2a need a small file. If it cannot be written, the app starts without it and says so in its log. Then a script in the window could still make the computer look up a name, if it got past W2.
- **Memory.** Neither Go nor the web view can reliably wipe a string. A value that was shown or copied can stay in the app's memory until it exits.
- **Token reach.** Browser sign-in uses the Azure CLI's public client ID, so its tokens can do whatever `az` could do for that user. Key Vault has no narrower option that works without an app registration.
- **Unsigned macOS builds.** Until the app is notarized, macOS cannot vouch for who built it. Checksums and provenance (R5) are the substitute.
- **Linux sign-in.** The SDK keeps its encryption key in the kernel keyring, so users sign in again after a reboot.
