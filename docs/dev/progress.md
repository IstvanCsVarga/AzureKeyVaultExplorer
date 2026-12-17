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
3. Work through a real vault (step 8). On macOS, also replace an exported file in the Documents folder.
4. Change these settings of the repository on GitHub:
   - Actions: give workflows read-only rights, and do not let them approve pull requests. Both are open now. The new workflows ask for what they need themselves.
   - Releases: make them immutable. Then nobody can swap a file after it is published, not even with a stolen token. Drafts are not affected.
   - Security: let people report vulnerabilities privately on GitHub, next to the address in `SECURITY.md`.
   - About: the description, the topics (`dotnet`, `uno-platform`) and the link are still those of the old app. The link leads to the original app in the Microsoft Store, so whoever clicks it gets another program.
5. Decide about Apple's developer program (99 US dollars a year). With it, macOS opens the app without a detour through the system settings, and keeps the sign-in over an update.

Needs an explicit OK each time: pushing or opening a PR, creating the Homebrew tap, renaming the repository, tagging a release, submitting to winget.
