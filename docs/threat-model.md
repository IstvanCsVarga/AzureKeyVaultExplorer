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
| W2 | A content security policy allows only the app's own files: no inline scripts, no outside connections, no text turned into markup or code, no other windows, downloads or messages that look like the system's | A | done: `TestPagesAreLockedDown`, `TestNothingLeavesTheWindow` |
| W2a | What gets past such a policy is switched off as well: WebRTC, early connections and name lookups | A | done: `TestNothingLeavesTheWindow`. On macOS and Linux, a name server saw lookups without this and none with it. Windows has two locks, a header and arguments for the browser, and each was enough alone in Chrome 159 |
| W3 | The window may call only the app's own service. Wails' clipboard, browser, dialog, event and window calls are refused in Go | A | done: `TestTheWindowCallsOnlyTheService`, `TestOtherWailsAddressesAreClosed`, `TestNothingLeavesTheWindow` |
| W4 | The window sends names, never URLs or file paths. Go checks each name and builds the address itself, and asks the user where to save a file, or which one to read. The window never gets to see what is in that | A | done: `TestNamesAreChecked`, `TestExportPrivateCertificate`, `TestImportSecrets` |
| W4a | The window only reaches vaults that Azure lists among the user's, or that the user has agreed to open. Whoever runs a vault can see in its log which names were asked for, so a script could otherwise send a secret out as a name | A | done: `TestVaultsThatAzureDoesNotList`, `TestVaultsWithoutTheList`, `TestNothingLeavesTheWindow` |
| W5 | The window cannot navigate away from the app, nor open another program | A | done: `TestNothingLeavesTheWindow`. On Windows the page itself refuses, because Wails does not let Go do it |
| W6 | Releases have no developer tools. They would show everything in the page | A, D | done: `TestTheAppInItsWindow`, with the release's settings |
| W7 | A secret value reaches the window only on Reveal. It is hidden again after a while and when the selection changes | A, D | done: hidden after 30 seconds, when another item, version or tab is chosen, and when the window is hidden, also if the value is still on its way: `frontend/src/secrets.test.tsx`, `TestTheAppInItsWindow` |
| W8 | Autofill, spellcheck and autocorrect are off for every field | D | done: "no field keeps or checks what is typed" in `frontend/src/secrets.test.tsx` |
| W9 | A secret that is typed gets the same care as one that is shown: dots instead of characters, readable for 30 seconds at a time, and never copied, cut or looked up. It is gone from the page when the dialog closes. While it is hidden, it is in a password field, so that programs that use the accessibility interface only get dots, and on macOS other apps cannot read the keyboard | D | done: `frontend/src/changes.test.tsx`, `TestChangesInTheWindow`. What such programs get was measured in Chromium, and the protection of the keyboard on macOS, both by hand |

### Sign-in and tokens

| ID | Control | Against | Status |
|---|---|---|---|
| S1 | Tokens never leave Go | A | done: the window has no call that returns one. `TestTheAppInItsWindow` uses the finished page and finds none in anything it receives |
| S2 | Browser sign-in tokens are stored only in the operating system's protected store. If there is none, they stay in memory | D | done: `TestBrowserResume` on all three systems |
| S3 | Signing out deletes the stored tokens. Only one copy of the app runs, so no other one can bring them back. What was under way then, such as a change of tenant or a copy, no longer counts | D | done: `TestSignOut`, `TestSignOutDuringARefresh`, `TestSignOutWaitsForWritesInProgress`, `TestTheLastWishCounts`, `TestStay`, `TestSigningOutEndsACopy`, and for what another version has stored on macOS `TestTokensOfAnotherVersion`. On macOS and Linux a second copy ends and the first one comes forward |
| S4 | A browser opens only when the user asks to sign in | B | done: `TestExpiredSignIn`, `TestStart` |
| S5 | Vault addresses must be HTTPS and belong to Key Vault, and the SDK's check that a vault's sign-in challenge matches its domain stays on. A vault's token never follows a link or redirect away from it | A, C | done: `TestForgedChallengeGetsNoToken`, `TestNamesAreChecked`, `TestListsStayWhereTheyAre`, `TestRedirectsAreNotFollowed` |
| S5a | Nothing outside the app picks the login page: the `AZURE_AUTHORITY_HOST` variable is ignored | A | done: `TestBrowserSignIn` |
| S5b | A proxy only learns which hosts are contacted. What anybody on the way can make up is not shown: neither what a proxy says, because that part is not encrypted, nor the names in a certificate. The script that some companies use to pick a proxy gets the host and nothing else, and macOS and Windows run it outside of the app. On Windows, nobody on the network can offer one, although Windows itself would ask for it. On macOS somebody can, but only if the user has switched on "Auto proxy discovery" | C | done: `TestProxiesOnlySeeTheHost`, `TestProxiesThatRefuse`, `TestProxiesInTrouble`, `TestCertificatesOfStrangers`, `TestProxyOfTheSystem`, `TestProxySettingsOfMacOS` |
| S5c | Strongroom signs in as the Azure CLI, or as an app of the user's company. Only a yes in a dialog of the system sets such an app, only while nobody is signed in, and not before what was stored for the other one is deleted. It only signs in to its own tenant. Going back to the Azure CLI needs no question | A, mistakes | done: `TestSetApp`, `TestSetAppKeepsTheAzureCLI`, `TestSetAppDuringASignIn`, `TestSetAppForgetsTheOldProblem`, `TestSetAppNeedsTheOldTokensGone`, `TestCompanyApp` |
| S6 | `az` only gets plain letters, digits and `._:/-` as arguments. On Windows it is a batch file, so a shell reads them, and vaults and tenants choose some of them | A, C | done: `TestCLIOnlyGetsPlainArguments`, `TestVaultsCannotRunCommands`, `TestParseTenantID` |
| S7 | Text that comes back through the browser is never shown, because any website can send some to the sign-in port | B | done: `TestBrowserSignInFails` |
| S8 | The account on display is the one in use, also after `az login` as someone else | mistakes | done: `TestSessionNoticesAnotherUser`, `TestAnotherUserInTheAzureCLI` |

### Changes to Azure

| ID | Control | Against | Status |
|---|---|---|---|
| C1 | Nothing changes in Azure without a yes in a dialog of the system. Go shows it and says in it what will happen and where, so a script in the window can neither skip nor answer it. Return and Escape never mean yes, and a click only does once the question has been there for a second, so that nobody agrees by accident. Only one is open at a time, and a yes does not count once the window has given up or somebody has signed out | A | done: `TestChangesNeedAYes`, `TestAYesThatCameTooLate`, `TestOneQuestionAtATime`, `TestQuestionsNeedRealNames`, `TestQuestionsSayWhatChanges`, `TestQuestionsShowTheWholeContentType`, and with real dialogs `TestNothingLeavesTheWindow` and `TestADoubleClickIsNoAnswer` |
| C2 | Letting an address through a firewall keeps every rule and setting that is there. The vault itself says which address it sees, not the window or a website, and there is no rule where it would not help | A, mistakes | done: `TestAllowAddressKeepsWhatIsThere`, `TestAllowAddressAsksTheVault`, `TestAllowAddressThatWouldNotHelp`, `TestChangesWithoutAnAnswer` |
| C3 | "Give yourself access" assigns the two roles for reading, on that vault only, and only if the vault uses roles. Strongroom never switches anything on in a subscription | mistakes | done: `TestGrantReading`, `TestGrantReadingNeedsRoles`, `TestNothingIsSwitchedOnInTheSubscription` |
| C4 | A new secret never replaces one with the same name, and one yes makes one version. Editing changes what the user has changed and nothing else, also if somebody else was faster | mistakes | done: `TestCreateSecretLeavesOthersAlone`, `TestCreateSecretNeedsToKnow`, `TestUpdateSecret`, `TestChangesOfOthersStay`, `TestSaveSecretKeepsWhatOthersChange`, `TestChangesWithoutAnAnswer` |
| C5 | The window never says that something failed which Azure may have done. If there is no clear answer it says so, and reads the vault again | mistakes | done: `TestChangesWithoutAnAnswer`, `TestARequestThatWasSentIsNotTheProxysFault`, `TestGrantReadingInPart`, "a save without an answer has the vault read again" in `frontend/src/changes.test.tsx` |
| C6 | Strongroom only deletes a secret if Azure says that it can be brought back. After the yes it looks again, and deletes nothing if there are other versions by then than the question has said. It never purges, and it neither deletes nor brings back the secrets of certificates | A, mistakes | done: `TestDeleteOnlyWhatCanComeBack`, `TestDaysToBringBack`, `TestDeleteWhatTheUserSaw`, `TestDeleteLeavesOthersAlone`, `TestDeleteAndRecoverASecret`, `TestDeleteSecret`, `TestChangesWithoutAnAnswer` |
| C7 | An import only adds secrets, and leaves those alone that are there. A file with a mistake is refused as a whole, before anything is sent, and the message says where the mistake is but quotes nothing, because any part of the file can be a secret. One yes is for all of them: the question has their number, the first names and what is left out. It stops at the first trouble and says where | mistakes | done: `TestImportSecrets`, `TestImportRefusesTheWholeFile`, `TestImportLeavesOthersAlone`, `TestImportSaysWhatItDoes`, `TestImportThatStops`, `TestChangesNeedAYes` |

### Leftovers

| ID | Control | Against | Status |
|---|---|---|---|
| L1 | Copied secrets are marked as sensitive so clipboard managers skip them, are not synced to other devices, and are cleared after a timeout, which goes on while the computer sleeps, and on quit. Where Strongroom could not clear a secret again, it does not copy it | D | done: `TestSecretsAreMarkedOnTheClipboard`, `TestClearLeavesLaterCopiesAlone`, `TestClipboardInUse`, `TestASecretStaysAwayAfterQuitting`, `TestTimeAsleepCounts`, `TestNothingLeavesTheWindow`. On Linux this takes a clipboard of our own, because GTK's can neither carry the mark nor be cleared in the background: `internal/clipboard/linux` |
| L1a | Copying does not bring a secret into the window. A part of a shown secret is copied by Go as well, and only if the secret contains it. Of several copies, the last one wins | D, mistakes | done: `TestCopyNeverShowsTheValue`, `TestCopyAPart`, `TestTheLastCopyWins`, `frontend/src/secrets.test.tsx` |
| L1b | The browser never hands out a shown secret by itself. Copying a selection that touches it goes through Go, wherever the selection starts and from the moment the value appears. Nothing can be dragged out of the window. On Linux a selection is not offered for pasting with the middle button, and on macOS neither Services nor Writing Tools nor Look Up get what is selected or typed | D | done: "copying a shown secret by hand goes through the app", "the browser cannot copy a value in the moment it appears either" and "nothing can be dragged out of the window or looked up ..." in `frontend/src/secrets.test.tsx`, `TestTheAppInItsWindow` on macOS, X11 and GNOME |
| L1c | The window says what is on the clipboard: the secret's name and vault, if it is only a part or an older version, an earlier secret that is still there after a copy that failed, and one that could not be cleared in time. It stops saying so once something else has been copied | mistakes | done: `frontend/src/secrets.test.tsx`, `TestHolds` |
| L2 | Wails logs every call with its arguments and result at debug level. Strongroom never enables that level | D | done: `TestNothingLeavesTheWindow` looks for a revealed secret in the log |
| L3 | Files go to a place that the user picks in a dialog of the system, readable only by them. Nothing is written into a file that is there already, because others may have it open. A private key is only saved with a random password. The window never gets that: it goes to the clipboard like a secret, and is forgotten when the user signs out | D | done: `TestExportPrivateCertificate`, `TestExportsReplaceFiles`, `TestExportsThatDoNotHappen`, `TestPrivateCertificateOpensElsewhere`, `TestChangesInTheWindow`. Windows and shared folders: see the known limits |
| L3d | Secrets only go to a file after a yes in a dialog of the system, which has their number, the first names and that the file is not protected. Nothing is read before that. The file has the values as they are, or there is none: disabled secrets and those of certificates are left out, and the window says which. It also says if Strongroom could not import the file again, and if Excel would take a value for a formula, because whoever can write to a vault could have one send the others away. The window never gets the values | A, D, mistakes | done: `TestExportSecrets`, `TestExportsOfSecretsThatDoNotHappen`, `TestExportThatCannotBeImported`, `TestExportOfSecretsThatChange`, `TestIsFormula`, `TestExportOfNothing` |
| L3a | The web view writes no secret to the disk, neither one that was shown nor one that was typed | D | done: `TestTheAppInItsWindow` and `TestChangesInTheWindow` search its files |
| L3b | The app's memory does not end up on the disk when it crashes, whether the system writes it there or a program such as Ubuntu's Apport | D | Linux done: `TestCrashesLeaveNoMemoryBehind`. macOS writes none unless somebody has switched that on. For Windows see the known limits |
| L3c | Removing the app on Windows removes its tokens, settings and the files of the web view | D | done: `TestInstaller` on Windows. Packages for macOS and Linux cannot do that, so the README says what to delete |
| L4 | The settings file holds no secrets and is readable only by the user | D | done: `TestUpdatePersists`, `TestSavingLeavesOneFile` |
| L5 | Error messages and logs carry no tokens or secret values | D | done: secrets print as "(secret)" and cannot become JSON by accident (`TestValuesDoNotPrint`, `TestErrorsDoNotQuoteTheSecret`, `TestWriteErrorsDoNotQuoteTheSecret`); neither `az` output nor answers of the login server are quoted (`TestCLIOutputIsNeverRepeated`, `TestBrowserSignInFails`); the window only gets sorted errors (`TestEveryErrorIsMadeForTheWindow`). The log has the messages of calls that failed, with the vault's name and the user's ID in Azure. `TestChangesInTheWindow` finds neither a secret that was typed nor a file's password in it |
| L6 | No telemetry. The app talks to `login.microsoftonline.com`, `management.azure.com` and `*.vault.azure.net`. To find newer versions it asks `github.com`, which sends it on to `release-assets.githubusercontent.com`, and tells them nothing but the address it comes from. The user can switch that off | C | partial: `internal/egress` refuses every other address (`TestAllowed`, `TestRedirectsAreNotFollowed`, `TestAllowedForReleases`, `TestRedirectsOfReleases`), and `backend.go` gives its clients to everything. `TestUpdateNotWanted` for the setting. To be watched with a real account |
| L6a | Tokens cannot go to GitHub. Azure and GitHub have separate clients, and neither reaches the other's addresses | A, C | done: `TestAllowed`, `TestAllowedForReleases` |

### Development and release

| ID | Control | Against | Status |
|---|---|---|---|
| R0 | The macOS app uses the hardened runtime, so other programs of the user cannot load their code into it. The packages for Linux use the system's WebKit, which gets its security fixes from there, and its sandbox | malware, A | done: tried by hand, with and without |
| R1 | Wails can serve the app over HTTP for testing. That build compiles only with demo data, so it can never expose a real vault | B | done: `TestServerModeNeedsTheDemo` |
| R2 | Go and npm dependencies are locked with checksums. npm versions must be a week old, come from npm's registry under their own name, and may not run install scripts | E | done: `go.sum`, `frontend/.npmrc`, and `.github/npm-lock.mjs`, which CI runs and which noticed every lock file that was doctored as a test |
| R3 | GitHub Actions are pinned to commits and get read-only tokens unless a job needs more. No build trusts a cache. The container in which a package is tried is pinned too, and cannot change the package | E | done: zizmor, which looks for holes in workflows, finds none |
| R3a | Builds require a Go version without known vulnerabilities | E | done: `go.mod`, checked with govulncheck |
| R4 | Every pull request runs vulnerability scans for Go and npm, and CodeQL. So does every Monday, because new findings come without a commit | E | done: `build.yml` and `codeql.yml` |
| R5 | Releases ship with checksums and signed build provenance. A release starts as a draft, which somebody has to try and publish. After that, GitHub lets nobody change its files | F | done: `release.yml`, and immutable releases in the settings of the repository. For 2.0.0, every package had its signature and the right checksum |
| R5a | Strongroom only tells people about a release, and only installs one, if the owner has signed its checksums, with a key that neither GitHub nor the build has. So whoever takes over the repository cannot send anything to the users. Before it signs, `build/sign.sh` makes sure that GitHub has built every file from the commit that the owner has tagged, and that the list has these files and no others. The version is part of what is signed, and nobody can bring back one that is older than what a user has | E, F | done: `TestNewerTrustsOnlyTheOwner`, `TestNewer`, `TestListsOfFiles`, `TestSignatureOfSSHKeygen`, `TestNewerWithoutAKey`, `TestSign` |
| R5b | What is installed is the file that the owner has signed, and goes into a folder that only this user can open. Nothing is downloaded before the user wants that, once or always. A script in the window could want it too, but only gets the newest version that the owner has signed, and cannot say which one or from where. On macOS the new app has to have an intact signature, and changes places with the old one in one step | A, C, E, F | done: `TestDownloadsAreChecked`, `TestInstall`, `TestInstallThatFails`, `TestInstallUpdate`, `TestUpdateThatWasWithdrawn`, `TestUpdatesWhereNothingCanBeInstalled`, `TestInstallerIsStarted`, `TestAnAppThatReplacesItself`, and `TestInstaller` on Windows. To be watched on a real Mac with a real release |
| R6 | The installer for Windows needs no administrator. If WebView2 is missing, it runs Microsoft's installer for it, whose signature CI checks | E, F | done: `TestInstaller` on Windows, and a step of `build.yml` for the signature |

## Known limits

- **Sign-in can be disrupted, not hijacked.** While the browser is open, the sign-in library listens on a random local port. A website that finds the port can make the sign-in fail, but it cannot finish one: that needs a random value only the real login page receives.
- **Crashes.** If the app crashes or is forced to quit, a copied secret stays on the clipboard until something else is copied. On Linux computers whose administrator has set the hard limit for crash files to 0, a program such as Ubuntu's Apport can still take the app's memory: only an administrator can raise that limit to 1, which would stop it. If the web view of Windows crashes, it keeps a part of its memory in a file, and [sends it to Microsoft](https://learn.microsoft.com/microsoft-edge/webview2/concepts/data-privacy) if the user has allowed Windows to do so. Wails has no setting for that.
- **Full disk.** The measures of W2a need a small file. If it cannot be written, the app starts without it and says so in its log. Then a script in the window could still make the computer look up a name, if it got past W2.
- **Names in a vault's log.** Somebody who can read the log of one of the user's own vaults sees which names were asked for. A script in the window could tell them a secret that way.
- **Firewalls and tags changed at the same moment.** Azure takes the rules of a firewall and the tags of a secret only as a whole, and has no way to notice that they have changed in between. If somebody else changes them in the fraction of a second between reading and writing, their change is lost.
- **Exported files on Windows and in shared folders.** On Windows the folder decides who can read a file. In the user's own folders that is them and the administrators. A folder on macOS can pass its own access list on to new files. A private key has its password in both cases.
- **Files with secrets.** Such a file is plain text, because other programs have to be able to read it. Only the user can open it at first, but backups, synced folders and other programs of the user get to see it, and deleting it may leave copies. Strongroom says so, and cannot do more.
- **Dialogs for saving.** Return means "Save" in these, as in every app. A script in the window could so have a file saved by somebody who was about to press Return, but the file stays on the computer, and one with a private key needs its password.
- **"Show the value" while typing.** Then the secret is in an ordinary field, for 30 seconds at most. Programs that use the accessibility interface can read it there, and macOS does not protect the keyboard.
- **Networks that look into encrypted traffic.** If a company has put its own certificate authority on the computer, its proxy can read all that Strongroom sends and receives, tokens and secrets included, as with browsers and `az`. Strongroom trusts the same authorities as the system, because it could not work there otherwise.
- **Memory.** Neither Go nor the web view can reliably wipe a string. A value that was shown or copied can stay in the app's memory until it exits.
- **Token reach.** Browser sign-in uses the Azure CLI's public client ID, so its tokens can do whatever `az` could do for that user. Key Vault has no narrower option that works without an app registration. A company can register an app that may only use Azure Service Management and Key Vault, and Strongroom can sign in as that. Only Microsoft knows who runs an app, so Strongroom cannot tell a made-up one from the company's. It says so in its question.
- **A stolen key of the owner.** Whoever has it, and can also publish on GitHub, can send a version to everybody who lets Strongroom install them by itself. That is why it needs both, and why the key has a passphrase and is in no service.
- **Silence about new versions.** Somebody who controls the network or the repository cannot offer a version of their own, but can keep Strongroom from hearing of a new one. The settings say when it could not look. Somebody who controls the repository can also pass off an earlier release as the latest. Whoever has an even older one would then get that, although the owner has replaced it since.
- **A build step that was taken over.** The owner signs what GitHub has built from the tagged commit, without seeing whether an action or a package has put something into it. That is why these are pinned (R2, R3), and why there are few.
- **Unsigned macOS builds.** Until the app is notarized, macOS cannot vouch for who built it. Checksums and provenance (R5) are the substitute. Each version is another app to macOS, so it would ask for a password before a new one may read the sign-in of the old one. Strongroom deletes that sign-in instead, and the user signs in again after an update.
- **Linux sign-in.** The SDK keeps its encryption key in the kernel keyring, so users sign in again after a reboot.
