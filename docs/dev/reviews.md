# Adversarial reviews

After each step, independent reviewers try to break the change. A finding counts only if a run proves it. Each entry records what was found and what happened to it.

## Steps 1 to 3: scaffold, search, settings, clipboard, sign-in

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

## Step 4: vault discovery, items, errors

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

## Step 5: the window

Two reviewers, working separately. The first found 13 problems, the second 29, among them all of the first one's. All were rerun before anything was changed, and none was dropped.

**Intent.** A value is in the window only after "Show value", and gone afterwards. What is copied is what the user meant, and the bar tells the truth about it. The browser never copies, drags, prints or fills in a secret. Text from Azure is neither markup nor mistaken for the app's own words. A failure never looks like "empty". Nothing acts on what the user does not see. Another account or tenant starts over. The keyboard and screen readers reach everything. Large vaults stay quick.

**Fixed**

| Finding | Severity | Fix |
|---|---|---|
| Selecting more than the value, or dragging from outside of it, let the browser copy it, unmarked and for good | high | "copying a shown secret by hand goes through the app", "nothing can be dragged out of the window or looked up ..." |
| Signing out was undone by a change of tenant, or by an answer of `az`, that came later. A copy under way still reached the clipboard | high | `TestTheLastWishCounts`, `TestSigningOutEndsACopy` |
| The shortcut copied the current version while an older one was open | high | "an older version is shown and copied when it is selected" |
| Pages that arrived moved the rows, so a click on "Copy" took another secret | medium | "items that arrive leave the row under the pointer there", and the tests around it |
| macOS: Services and Writing Tools got a secret that was shown and selected | medium | `keepText` in `native_darwin.go`: `TestTheAppInItsWindow` |
| Linux: any app could paste a selected secret with the middle mouse button, also after it was hidden | medium | `keepSelections` in `native_linux.go`: `TestTheAppInItsWindow` |
| After a copy that failed, the bar kept quiet about the secret that was still on the clipboard | medium | "a copy that fails leaves the earlier one, and the bar says so" |
| If the clipboard could not be cleared in time, the bar went away as if it had been | medium | "a secret that should be gone by now and is not" |
| The panel showed one version with the facts of another | medium | "an older version keeps its own facts ..." |
| One key on the closed list of tenants changed the tenant and closed every tab | medium | Now a dialog with a button: "the tenant only changes once another one is chosen" |
| Linux: Ctrl+W ended the app, and Backspace deleted nothing | medium | The window has no menu there: `TestTheAppInItsWindow` presses real keys |
| Two clicks on a value copied a part of it that the bar called the secret. Three clicks failed | medium | "copying a part is called that" |
| Closing something left the keyboard nowhere, lists could only be sorted with a mouse, shortcuts depended on the keyboard's layout, and on Linux Tab got stuck in a hidden part of WebKit | medium | "closing something hands the keyboard on", "sorting by a column, and back", "shortcuts work with every keyboard layout", `TestTheAppInItsWindow` |
| A "Clear now" that had to try again took away what had been copied in the meantime | low | `TestFlushLeavesALaterCopyAlone` |
| Enter in "Find a vault", pressed while the list was loading, opened what was typed after it | low | "Enter does not act on what is typed after it" |
| A list that was still loading looked complete | low | "a list that is still loading does not look complete" |
| Failures and their buttons outlived a sign-in or a change of tenant. One of these buttons led into another tenant | low | "a problem does not outlive the session it is from", "a failure of the former tenant goes with it" |
| A sign-in cancelled in its last milliseconds went through, and the window said that nobody was signed in | low | `TestStay`, "a sign-in that is cancelled too late" |
| An extra sign-in that failed said "You are not signed in" | low | "a tenant that wants a sign-in first offers one, and the old one stays" |
| Refreshing a list that had grown, or signing in for another vault, lost the user's place | low | "refreshing a list that has grown keeps the user's place", "signing in again keeps everything in place ...", `TestFindAfterSigningInAgain` |
| Nothing said that the tenants could not be loaded | low | "tenants that cannot be listed are not passed off as none" |
| A subscription called "Pinned" took the place of the pinned vaults, and tenants with the same name looked alike | low | "a subscription's name never replaces another group", "tenants are told apart by their domain" |
| Tags without a value were left out, and long names of tags were cut | low | "every tag is listed with its whole name" |
| Contrast below 4.5 to 1, and a structure that screen readers cannot follow | low | axe-core has no complaints left in 17 states, light and dark |
| In a small window, a long name pushed "is on the clipboard" out of the bar | low | `ClipboardBar.tsx`, looked at in 820 × 520 |
| Linux: a white flash at the start with "dark" chosen on a light desktop | low | `showTheme` in `main.go`, "until the user's theme is known, the window's own colour shows" |
| On Windows, copying a whole selected value would have dropped its last line break | low | `selectedIn` in `Details.tsx`: "copying a shown secret by hand goes through the app" |
| A dismissed notice came back, a pin with capitals was not found, the bar went on after something else had been copied, and two versions made in the same second showed the same value | low | "a pin holds in any case", "the bar goes away once something else is on the clipboard", `TestHolds`, "each version gives its own value" |

**Found while fixing this**

- The first fix for the middle mouse button went too far: nobody could copy selected text on Linux any more. The test had only selected once.
- Choosing the current tenant while a change to another one was under way did not stop that change.
- On a busy computer the browser could copy a value in the moment it appeared, before the page was looking after it.
- Pressing Enter in "Find a vault" while the vaults were loading offered to open one by its name, although it was on the list.
- The app stayed light when a Linux desktop turned dark.

**What held.** No data race. A value is gone from the page after hiding it or changing tabs. The page calls nothing but its own address. 10,000 secrets stay quick. Nothing runs over the edge at 820 × 520.

## Step 6: changes to Azure, files, access

Two reviewers, working separately. The first found 11 problems, the second 17, and 7 of them are the same. All were rerun before anything was changed.

**Intent.** Nothing changes in Azure without a yes in a dialog of the system, and what happens is what that dialog says. A new secret never replaces another, an edit changes only what the user changed, and a value arrives exactly as it was typed or pasted. A secret that is typed gets the same care as one that is shown. A private key only leaves in a file that nobody else can open. Help with access gives the two roles for reading, on that vault only, and keeps every rule of its firewall. A failure never looks like a success, or the other way round, and what was typed survives it. The list shows what Azure has, and never hides what was just saved. Keyboard and screen readers reach everything.

**Fixed**

| Finding | Severity | Fix |
|---|---|---|
| The second click of a double click said yes to a question that had just appeared and that nobody had read. A script in the window could have used this | high | The button for yes works after one second: `TestADoubleClickIsNoAnswer` with a real mouse, `TestNothingLeavesTheWindow` |
| Linux: a key pasted with the middle mouse button was saved with spaces instead of line breaks, or another text was saved, the one on the clipboard | high | The dialog takes the text that the browser is about to insert: `TestSecretsArriveAsTheyWere`, `TestChangesInTheWindow` |
| Edits and new versions put tags and content type back to what they were when the user had opened the secret, and so undid what others had changed | medium | Go merges the user's changes into what the vault has now: `TestChangesOfOthersStay`, `TestAddVersion`, `TestSaveSecretKeepsWhatOthersChange` |
| When Azure was busy, the SDK sent changes again. So one yes could save a secret three times, a new secret could end up as a version of somebody else's, and firewall rules were written back seconds after others had changed them | medium | Such changes are sent once: `TestChangesWithoutAnAnswer` |
| When Azure gave no clear answer, the window said that the change had failed, although it may have been made | medium | "Unsure" for every change: `TestChangesWithoutAnAnswer`, "a save without an answer has the vault read again" |
| A hidden secret with several lines could be read by any program that uses the accessibility interface, in Chromium at least | medium | While it is hidden, it is in a password field: "a hidden secret is in a password field, also if it has line breaks" |
| What was typed was lost if the vault could not be read after signing in again | medium | "having to sign in again does not lose what was typed" |
| In a small window the message that a save had failed was out of sight | medium | It stands next to the button: "a refused change says so next to the button, and in view" |
| A search hid the secret that was just edited, and closed its details | medium | "a search does not hide what was just saved" |
| Waiting for access ended when the first of the two roles worked | low | "a vault can open in parts" |
| Access was offered where it could not work: for private addresses, and by what the list had said about a vault earlier | low | `TestTheWindowKnowsWhichAddressesWork`, `TestGrantReadingNeedsRoles` |
| The question cut a long content type without a sign, and said of a new version that its tags change when they did not | low | `TestQuestionsShowTheWholeContentType`, `TestQuestionsAboutANewVersion` |
| The version before a new one was still called the current one. If the versions could not be read, the current one was called older | low | "the version before a new one is not taken for the current one" |
| What was typed while the window said "Saving…" was dropped | low | The fields are locked: "nothing can be changed while it is being saved" |
| The details of a new secret closed while a large vault was still loading | low | "a new secret stays there while the rest of a large vault is on its way" |
| After an edit the keyboard was on "Open in the Azure portal" | low | "the button for editing stays where it is after a change" |
| Screen readers did not hear that a vault had opened by itself | low | "people who manage a vault can give themselves access, and it opens by itself" |
| A file with a private key kept the permissions of the file that it replaced | low | Nothing is written into a file that is there. It is removed first: `TestExportsReplaceFiles` |
| "Strongroom does not keep it" stood next to "Copy its password" | low | The text asks to put the password somewhere safe before the details are closed |

**Found while fixing this**

- If Azure gave only one of the two roles, the window spoke of a plain refusal: `TestGrantReadingInPart`.
- A vault was called empty while a part of it could not be read: "a vault is not called empty while a part of it is missing".
- The test for changes without an answer had switched the SDK's repeats off, so it could not see what they do. It uses the app's own client now.

**Dropped**

- *On macOS, a file saved in a folder whose access list is passed on can be read by others.* Whoever shares a folder that way shares what is saved there, as from any other app, and a private key has its random password.
- *Two versions that others save within the same second cannot be told apart.* Azure counts in seconds. The reviewer's way to get there were Strongroom's own repeats, which are gone.

**What held.** No change without a yes, one question at a time, and no yes that comes too late. Unlisted vaults are not contacted before the yes. Typed secrets never reached the clipboard or the middle mouse button, 12 difficult texts pasted with Ctrl+V arrived exactly, and malformed calls never showed the value. Both ways to get access work with the keyboard alone. No data race, and nothing runs over the edge at 820 × 520.

Afterwards 60 lines of the Go code and 202 of the page were broken one at a time, and the protections of the window in the real window. One breakage went unnoticed, and that one has no effect.

## Step 7: packages, CI, proxies, texts

Two reviewers, working separately. The first found 6 problems, the second 16, and 5 of them are the same. Each was checked again before anything was changed, by running it or in the source.

**Intent.** The packages install, start, update and go away cleanly, with the protections and licences that the texts promise, and say nothing about the computer that built them. CI notices what is broken. Nobody outside gets the right to write, or changes a release. Strongroom follows the proxy as it is set and tells it nothing but the host, and odd settings neither crash nor stop it. After an update on macOS nobody is asked for a password, and the reason for signing in again is clear. Every statement and command in the texts is true.

**Fixed**

| Finding | Severity | Fix |
|---|---|---|
| A pull request could bring another package into the page, or one from another server, and the check of the npm packages said that nothing was wrong | high | The name comes from the place of the package, and a second lock file is refused: `.github/npm-lock.mjs`, tried with both pull requests |
| On Ubuntu, a crash gave the app's memory to Apport, which writes it to the disk | high | The limit for such files is 1, which stops both: `TestCrashesLeaveNoMemoryBehind` |
| What a proxy says and what stands in a stranger's certificate was shown as the reason why something had failed | medium | `TestProxiesThatRefuse`, `TestCertificatesOfStrangers` |
| On a full disk, an update on Windows removed the old version and left a part of the new one | medium | All files are written first, then swapped in: `TestInstaller` |
| CI tried the package for Fedora in a container that could have changed the packages before they were uploaded, and took whatever image had that name | medium | It is pinned and can only read them: `build.yml` |
| Proxies with `https://` and `socks=` in the settings of Windows, and a script that stands in the settings of macOS itself, did not count | medium | `TestProxySettingsOfWindows`, `TestProxySettingsOfMacOS` |
| The scripts that try the packages passed an app without a window, one with an empty page, and on macOS a program that does nothing | medium | They want to see the page at work: `build/linux/check.sh`, `build/darwin/check.sh`, `TestInstaller` |
| If the first start after an update on macOS was offline, the reason for signing in again never appeared | low | `TestTokensOfAnotherVersion` |
| On a busy computer, the list of checksums could contain itself | low | `release.yml` |
| The .rpm named the computer that had built it, and left a folder behind | low | `nfpm.yaml` |
| The notices missed licences that only stand in somebody's code | low | `TestGoParts`, `TestUnnamed` |
| `wails3 dev` never showed a change of the page | low | It builds the app again: `config.yml` |
| Four statements in the texts were wrong: that nobody on the network can offer a script for proxies, how `NO_PROXY` counts, what Xwayland is called on Fedora, and that `apt remove` leaves nothing | low | Corrected. The first one was only wrong for macOS |

**Found while fixing this**

- In the high contrast mode of Windows, nothing showed which item, tab or vault was chosen.
- `wails3 dev` would have missed every change in a checkout below a folder called `src`.
- The first version of the check for a window also counted an invisible one, which every GTK program has.

**Dropped.** Nothing.

**What held.** Installing, starting and removing on fresh systems, the hardened runtime, the sandbox of the page, and what the workflows may do. A proxy only learned the host, and no password of a proxy got into an error. A locked keychain cost nobody their sign-in.

## Before step 8: the whole app

One reviewer, who found 7 problems. A second one had to stop early and reported nothing. Each problem was seen to happen here before anything was changed. Two of them came from the fixes of the review before.

**Intent.** Somebody without `az` can do everything, and what the window says is true. The app stays right for days, while networks change, the computer sleeps and the sign-in runs out. The threat model holds where parts meet. No secret gets into a log, a file, a title, an error or a history. Thousands of vaults, 25,000 items in one, the largest values and an Azure that is busy are no trouble. The texts are true.

**Fixed**

| Finding | Severity | Fix |
|---|---|---|
| After a change of the network, every request waited three minutes on a dead connection, and trying again went to the same one. Over HTTP/1.1 it was a minute, once | medium | `TestConnectionsThatGoDead`, `TestConnectionsFromBeforeTheSleep` |
| Behind a proxy, a change that the vault had saved could be reported as "something answers instead of Azure". It has to say that nobody knows | medium | `TestARequestThatWasSentIsNotTheProxysFault` |
| A proxy that hung up once was called something that answers instead of Azure, and nothing was tried again | medium | `TestProxiesInTrouble` |
| After connecting to the VPN, trying again still took the way around it | low | `TestTryingAgainTakesANewWay` |
| After a start without a network the window said "try again", but nothing on it did | low | "a start without a network can be tried again" in `frontend/src/signin.test.tsx` |
| In high contrast, nothing showed which vault of the list was open | low | "the open vault is marked in the list" in `frontend/src/vaults.test.tsx` |
| Behind a proxy, a deleted vault and a mistyped name were reported as something that interferes | low | `TestProxiesInTrouble` |

**Found while fixing this**

- The app asks a vault three things at once. In 2 of 3,000 tries, one of them still caught the old connection when trying again, and took the others with it: `TestTryingAgainWithSeveralRequests`.

**Dropped.** Nothing.

**What held.** 25,000 secrets and 5,000 vaults. The check of the npm packages. What happens to the sign-in of another version. The checks of the clipboard, of exports and of the questions before a change. No password of a proxy got into an error.

## Before step 8: the fixes, and where the real Azure differs

One reviewer, who found 6 problems, all low. Each was run again here, or read in the code, before anything was changed. The first came from the fixes of the review before, and the second was a gap in them.

**Intent.** The fixes hold and cost nothing in everyday use. Where the real Azure and the real `az` answer differently from the made-up ones of the tests, the app is still right, and so is what it advises.

**Fixed**

| Finding | Severity | Fix |
|---|---|---|
| Every request that was given up, such as by going on to the next item, and every missing role led to a new connection and another search for the proxy | low | `TestGivingUp`, `TestRefusalsForTheNetwork` |
| A script for proxies that can only be had inside the VPN was not asked for again for a minute, so trying again failed | low | `TestTryingAgainAsksForTheProxy` |
| With the session of `az` and no network, the window showed a traceback of Python's | low | `TestFromCLIFails` |
| For a chosen version of a certificate, the window offered to save a private key that cannot leave the vault | low | `TestPrivateCertificateThatStaysInside`, `TestCertificateGoCannotRead` |
| A certificate could not be saved with its key if its PEM starts with another certificate of the chain | low | `TestPrivateCertificate` |
| For keys and certificates, the window told people to ask for a role that opens neither | low | "the role for" in `frontend/src/vaults.test.tsx`, "a missing role for details and files" in `frontend/src/changes.test.tsx` |

**Found while fixing this**

- Microsoft's page calls Strongroom "Microsoft Azure CLI", and nothing had prepared people for that. The window and the help do now.

**Dropped.** Nothing.

**What held.** Connections and locks under the race detector. What a proxy is blamed for. The fake answers like the real Azure in its errors, its paging and the versions of its interfaces, as far as Microsoft's documentation says. What `az` prints for a token.

**What nobody could check here** needs a real account: see the list in [progress.md](progress.md).
