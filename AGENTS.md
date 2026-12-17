# Instructions for coding agents

Strongroom is a desktop app for Azure Key Vault: a Go program with a [Wails](https://wails.io) window that shows a React page. [CONTRIBUTING.md](CONTRIBUTING.md) has the rules for everybody, the map of the folders and the style. Read it first. This page has what agents tend to get wrong.

## Commands

| What | Command |
|------|---------|
| Build | `wails3 build`. The tests need what it makes. [How to get `wails3`](docs/BUILDING.md) |
| Go tests | `go test ./...` |
| Tests of the page | `npm test` in `frontend/` |
| Types of the page | `npx tsc --noEmit` in `frontend/` |
| Try it without Azure | `go run -tags demo .` |
| Tests in a real window | `go test -tags "demo production" .` |

The last one opens windows, presses keys and uses the clipboard. Ask before you run it on somebody's computer. On Linux, put `build/linux/desktop.sh x11` in front of it.

## Rules

- Write the failing test first. A test that passes whatever the code does is worth nothing, so break the code once and see it fail.
- Never use a real vault, account or secret. The demo and all tests run against `internal/fakeazure`.
- Change only what the task needs.
- No new dependency without asking. Every package is one more to trust.
- Do not commit notes, plans or logs of your work, nor instructions that are only for you. `CLAUDE.md` and `.claude/` are ignored for that reason.

## Security

Strongroom holds tokens that can act as the user across Azure. The [threat model](docs/threat-model.md) lists every protection with the test that proves it. If you change one, update both.

- The page is not trusted. It may call the service in `internal/app` and nothing else, and Go checks everything that it sends.
- Tokens never leave Go. A secret only goes to the page when the user wants to see it, and never into a log, an error or a title. It only goes into a file if the user has said yes to that in a dialog of the system.
- All requests go through `internal/egress`. One client only reaches Azure, the other one only the releases on GitHub, and that one never gets a token.
- Nothing changes in Azure without a yes in a dialog of the system.
- `az` only gets plain letters, digits and `._:/-`. On Windows it is a batch file, so a shell reads its arguments.
- Text from Azure, a proxy or the browser is never markup, and what strangers can make up is not shown.
- If you find a weakness, do not write about it in a public issue, pull request or commit. [SECURITY.md](SECURITY.md) says where to report it.

## Easy to get wrong

- `internal/` knows nothing about Wails, except `internal/pressing`, which is for tests.
- Code for one system is in files such as `native_darwin.go`. What works on yours may not build on the others: `GOOS=windows go vet ./internal/...` finds the worst.
- Being offline, a busy Azure and a proxy in trouble are not "signed out". `internal/azure` and `internal/auth` sort errors by what the user can do about them.
- If Azure gave no clear answer to a change, say that it may have been made. Never repeat a change by yourself.
