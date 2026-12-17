# Strongroom progress

The state of the rewrite. Decisions and observations are in [log.md](log.md), review findings in [reviews.md](reviews.md), and security controls in the [threat model](../threat-model.md).

## Done means

A person with no Azure CLI can install Strongroom, sign in, find any vault in their tenant, and reveal, copy and edit secrets. Every control in the threat model is done or listed as a known limit. Tests pass on macOS, Windows and Linux, and the owner has used it on a real vault.

## Steps

Each step ends with an adversarial review. Its verified findings are fixed before the next step starts.

- [x] 1. Scaffold: Wails v3, React, window and server mode both run
- [x] 2. Search, settings, clipboard
- [x] 3. Sign-in and tenants. Tested against a fake login server; a real account is still to be tried
- [x] 4. Vault discovery, items, errors. Tested against a fake Azure
- [x] 5. UI on demo data, including opening a vault by name. Tested in the real window on macOS and Linux; Windows follows in CI
- [x] 6. Secret writes, exports, access fixes. Tested against a fake Azure, and in the real window on macOS and Linux; Windows follows in CI
- [x] 7. Packaging, CI, docs, icon. The jobs for Linux, macOS, the checks and the installer pass here, step by step. They have not run on GitHub yet, and nothing has run on real Windows
- [ ] 8. Real-vault check with the owner, then release. The owner has had a build to sign in with since 2026-12-17
- [ ] 9. Remove the C# code

## Waiting on the owner

1. An OK to push `go-rewrite` and open a pull request. Windows, and Ubuntu with AppArmor, can only be tried on GitHub's machines.
2. Sign in with a real account, through the browser and through `az`.
3. Work through a real vault (step 8). On macOS, also replace an exported file in the Documents folder. What to look at is in the list below.
4. Change these settings of the repository on GitHub:
   - Actions: give workflows read-only rights, and do not let them approve pull requests. Both are open now. The new workflows ask for what they need themselves.
   - Releases: make them immutable. Then nobody can swap a file after it is published, not even with a stolen token. Drafts are not affected.
   - Security: let people report vulnerabilities privately on GitHub, next to the address in `SECURITY.md`.
   - About: the description, the topics (`dotnet`, `uno-platform`) and the link are still those of the old app. The link leads to the original app in the Microsoft Store, so whoever clicks it gets another program.
5. Decide about Apple's developer program (99 US dollars a year). With it, macOS opens the app without a detour through the system settings, and keeps the sign-in over an update.
6. Decide before the release under which ID Strongroom signs in. Now it is the Azure CLI's. Nobody has to register or approve anything that way, but a company that blocks the Azure CLI blocks Strongroom too, also with a session of `az`. With an ID of its own, many companies would want an administrator to approve Strongroom first. Suggestion: keep the Azure CLI's for the first release, and later let people enter an ID that their company has registered.

## What only a real account can show

| Try | It should |
|---|---|
| Sign in through the browser | show your vaults without a second sign-in. Microsoft's page may say "Microsoft Azure CLI" |
| Look at the tenant at the bottom left | be the one of your work, with its name. Also try one where you are a guest, and a personal account |
| Open a vault with more than 25 items | show all of them |
| Open a certificate whose private key cannot leave the vault, also an older version | not offer to save it with its private key |
| Give yourself access to a vault that you manage but cannot read | open by itself. Note how long that takes |
| End all your sessions in your Microsoft account, then go on in Strongroom | ask you to sign in again, at the latest after an hour and a half |
| Run `az login`, wait for two hours, then start without a network | say that Azure does not answer, and go on when you try again with a network |
| Start outside your company's network or VPN, connect, try again | work at once, also with a proxy |

Needs an explicit OK each time: pushing or opening a PR, creating the Homebrew tap, renaming the repository, tagging a release, submitting to winget.
