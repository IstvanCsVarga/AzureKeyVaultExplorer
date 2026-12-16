# Strongroom progress

The state of the rewrite. Decisions and observations are in [log.md](log.md), review findings in [reviews.md](reviews.md), and security controls in the [threat model](../threat-model.md).

## Done means

A person with no Azure CLI can install Strongroom, sign in, find any vault in their tenant, and reveal, copy and edit secrets. Every control in the threat model is done or listed as a known limit. Tests pass on macOS, Windows and Linux, and the owner has used it on a real vault.

## Steps

Each step ends with an adversarial review. Its verified findings are fixed before the next step starts.

- [x] 1. Scaffold: Wails v3, React, window and server mode both run
- [x] 2. Search, settings, clipboard
- [ ] 3. Sign-in and tenants
- [ ] 4. Vault discovery, items, errors
- [ ] 5. UI on demo data
- [ ] 6. Secret writes, exports, access fixes
- [ ] 7. Packaging, CI, docs, icon
- [ ] 8. Real-vault check with the owner, then release
- [ ] 9. Remove the C# code

## Waiting on the owner

Nothing yet. Next one: sign in with a real account once step 3 is ready.

Needs an explicit OK each time: pushing or opening a PR, creating the Homebrew tap, renaming the repository, tagging a release, submitting to winget.
