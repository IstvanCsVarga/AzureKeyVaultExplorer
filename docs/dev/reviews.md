# Adversarial reviews

After each step, independent reviewers try to break the change. A finding counts only if a run proves it. Each entry records what was found and what happened to it.

## Steps 1 to 3: scaffold, search, settings, clipboard, sign-in (f11d896)

Two reviewers, working separately. They found 15 and 26 problems, 12 of them the same. Four controls that the threat model called done did not hold: S3, S6, L4 and R2.

**Intent.** Signing in never fails because of something Strongroom did. Tokens go nowhere but to the system's protected store, and are gone after signing out. "Sign in" is only said if signing in helps. Nothing a vault, a tenant or a website sends becomes a command or a message. A copied secret does not stay on the clipboard. Settings are never lost.

**Fixed**

| Finding | Severity | Fix |
|---|---|---|
| On Windows a vault's answer could run commands. `az` is a batch file there, and the shell that runs it takes what follows an `&` as another command | high | `az` only gets plain letters, digits and `._:/-`: `TestCLIOnlyGetsPlainArguments`, `TestVaultsCannotRunCommands` |
| On Linux desktops where `xdg-open` runs the browser itself, a sign-in only went on once the browser was closed. Until then signing out and every token request waited too | high | Strongroom opens the page itself and does not wait: `internal/browser`, `TestBrowserThatStaysOpen` |
| Being offline, a broken `az` and cancelled requests looked like an expired sign-in | high | `TestFromCLIFails`, `TestCancelledIsNotSignedOut`, `TestFromCLIHangs` |
| So did a connection that broke while the answer came in, and Microsoft being busy | medium | Each answer is read and judged at once: `TestOutagesAreNotSignedOut` |
| The error of a failed sign-in could hold access and refresh tokens | high | `TestBrowserSignInFails` |
| A disk that was full once left half a file of tokens, and from then on every browser sign-in failed | high | Tokens that cannot be read are deleted: `TestDamagedTokensAreReplaced`, `TestSignInWithDamagedTokens`, `TestTokensThatCannotBeSaved` |
| With two copies of the app running, tokens came back after signing out, and settings got lost | medium | Only one copy runs: `SingleInstance` in `main.go` |
| On Windows a secret stayed on the clipboard for good if another program was using it at the wrong moment | medium | `TestBusyClipboardIsClearedLater`, `TestQuittingWaitsForABusyClipboard`, `TestClipboardInUse` |
| If copying a second secret failed, the first one stayed on the clipboard | medium | `TestFailedCopyKeepsTheEarlierTimer` |
| A lookalike of Microsoft's login address passed the address check | medium | `TestAllowed` |
| On Windows, giving up on `az` left Python running | medium | `TestGivingUpStopsWhatAzStarted` |
| One hanging `az` held up every other request, whatever their deadlines | medium | `TestCLITokensDoNotHoldEachOtherUp` |
| Pasted texts and some patterns kept search busy for up to 26 seconds | medium | 256 characters, one second: `TestPastedTextIsNotSearchedFor`, `TestSlowPatternsAreGivenUp` |
| A power cut right after saving emptied the settings on XFS | medium | The file is on the disk before it gets its name. Repeated the power cut in a container: both settings are there |
| One typo in a name with hyphens found nothing | medium | `TestTyposInCompoundTerms` |
| After `az login` as someone else, the app showed one account and used the other | medium | Own error and reason: `TestSessionNoticesAnotherUser`, `TestAnotherUserInTheAzureCLI` |
| A website that finds the sign-in port could choose the text of the app's error | low | What comes back through the browser is never repeated: `TestBrowserSignInFails` |
| Sign-in: a good token was dropped if something `az` had started was still running. Running out of time while looking for `az` counted as "not installed". `az` was not found with `csh` and `tcsh`. An unfinished request to the sign-in port held everything up. The error after signing out had lost what to ask for | low | `TestFromCLIDoesNotWaitForOthers`, `TestGivingUpOnFindingTheCLI`, `TestFindCLIAsksAnyShell`, `TestBrowserThatStaysOpen`, `TestSignOut` |
| Settings and search: a leftover file decided who can read the settings. A second damaged file replaced the first. Patterns lost their spaces at the ends | low | `TestSavingLeavesOneFile`, `TestEveryUnreadableFileIsKept`, `TestSpacesInAPatternMatter` |

Fixing the damaged token file showed that it was worse on macOS: a finished sign-in hung for five minutes and then said that nobody had signed in.

The Windows findings were checked under Wine, because there is no Windows computer here. CI runs the same tests on Windows.

Afterwards 32 lines of these fixes were broken one at a time. The tests missed four, the worst of them a proxy that answers with a web page: the app would have thrown away a good sign-in. All 32 are noticed now.

**Open until step 7**

- `npm ci`, which the build uses, ignores the rule that packages must be a week old.
- The `wails3` build tool is not pinned.

**Dropped**

- *Programs that the user's shell starts in its startup files stay running.* As with any terminal, and stopping them could hit something the user wants.

## Step 4: vault discovery, items, errors (985a6c3)

Two reviewers, working separately. Together 19 findings, 7 of them reported by both. All were rerun before anything was changed.

**Intent.** The vault's token goes only to that vault. Names cannot point anywhere but to what they name. Secrets do not show in text, logs or errors. Each error has the right reason and a message fit to show. Everything Key Vault can hold can be opened. The fake behaves like Azure.

**Fixed**

| Finding | Severity | Fix |
|---|---|---|
| A list's link to its next page was followed to any Azure address with the vault's token, even to a secret's value | medium | Requests stay at the vault and on the list's path: `TestListsStayWhereTheyAre` |
| Redirects were followed, so asking for one secret could return another | medium | The HTTP client follows none: `TestRedirectsAreNotFollowed` |
| A secret printed in clear text from a struct's private field | medium | `Value` holds a function, which prints as an address: `TestValuesDoNotPrint` |
| An error quoted the secret if the answer was a success other than 200 | low | `TestErrorsDoNotQuoteTheSecret` |
| A vault in another tenant looked like an expired sign-in | medium | Own reason, with the vault's tenant: `TestSignInSolvesAProblem` |
| An untrusted certificate counted as "unreachable", and a proxy's web page as a decoding error | medium | New reason "intercepted": `TestInterceptedConnections` |
| A connection lost halfway counted as "other" | low | `TestExplainALostConnection` |
| Resource Graph's explanation was dropped | medium | `TestExplainResourceGraph` |
| Certificates with a secp256k1 key could not be opened | medium | Key Vault's own description is the fallback: `TestCertificateGoCannotRead` |
| Being asked to sign in again on a later page failed, because Key Vault's links name port 443 | low | `TestChallengeOnALaterPage` |
| HSM keys looked like software keys. Certificates did not show IP addresses. One documented firewall message was not understood. Two non-ASCII letters were accepted in vault names | low | `TestKeyTypes`, `TestCertificateNames`, `TestProblems`, `TestNamesAreChecked` |
| The fake could not open vaults with capitals, left out the port in links, crashed when a list got shorter, and opened disabled keys | low | `internal/fakeazure` |

While fixing this, the service turned out to remember only the last sign-in Azure had asked for, so a click in one tab could have answered another tab's request. Each problem now has its own.

**Dropped**

- *A certificate named "issuers" reads the vault's list of issuers.* The same vault, token and kind of request, and the answer cannot be read as a certificate, so nothing happens.
- *The SDK crashes if a vault's sign-in challenge names no tenant.* Key Vault always names one. Wails turns the crash into an error for that one call.
- *Certificates that are still being issued are not listed.* Deliberate: there is nothing in them to read yet.
