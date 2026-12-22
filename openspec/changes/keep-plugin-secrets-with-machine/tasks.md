# Tasks

## 1. The plugin secrets

- [x] 1.1 Tests first, one per scenario of "Plugin secrets stay with the machine", at the level where a switch and a capture are tested today for the MCP keys (the tests of `internal/ccfile` and of the callers of `SpliceCredentials` and `SeatWidePart`); "A switch keeps the plugin secrets", "A stored copy does not come back" and "A capture leaves them out" fail on the code before, and the report quotes that output; if they pass on the code before, stop and report
- [x] 1.2 `pluginSecrets` joins the list of the machine's keys; verify 1.1 passes and every existing test of the MCP keys passes unchanged
- [x] 1.3 The CHANGELOG entry at the top of "Since v0.24.1", marked as a fix, and `docs/reference.md` where it names the machine's keys; verify with `make release-check`

## 2. Verify

- [x] 2.1 `make fmt`, `go vet` for linux and windows, `go test` of the touched packages and in `internal/cli` only the tests of touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 2.2 A reviewer who did not build reads the diff against each scenario; the pull request lists the findings and what became of each

## 3. After the review

- [x] 3.1 Tests first for "A stash leaves them out": the stash write itself, and each Fable path that stashes (a switch of the Fable store with an unknown login and with the last install's login, a sign-in of a Fable login in use), reading the stored entry; they fail on the code before for all three keys
- [x] 3.2 The stash write leaves the machine's keys out in one place; verify 3.1 passes and no caller strips a second time without need
- [x] 3.3 The switch tests require the stash entry they read and compare the whole `pluginSecrets` with two plugins
- [x] 3.4 CHANGELOG, comments, proposal and design say what is: an old stored copy goes when that login is next stored, each credential store keeps its own secrets and nothing is carried between stores, the readers of the list
- [x] 3.5 `make fmt`, `go vet` for linux and windows, `go test` of the touched packages, `make release-check`, `openspec validate --all --strict`

## Workflow follow-up

- The pull request that lands the code archives this change.
