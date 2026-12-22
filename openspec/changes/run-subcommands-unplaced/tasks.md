# Tasks

## 1. The subcommands that are no start

- [x] 1.1 Tests first in `internal/cli`, one per scenario of "A subcommand of Claude Code that opens no session is no start", with a table row for each listed word and each word that stays placed: the arguments and the whole environment the command gets, the exit code, no session link, no line in the log, nothing printed by tycswap, the home and the store unchanged; "A login subcommand", "Each listed word", "Every start is refused" and "Inside a session" fail on the code before, the other four pass before and after
- [x] 1.2 The function that recognises the version and help call recognises these calls too, and they take the same path; verify 1.1 passes and `go test ./internal/cli -run '^(TestStartRowsThatStay|TestNoFableLoginNoChange|TestStartOfAVersionOrHelpCall)$'` passes unchanged
- [x] 1.3 The CHANGELOG entry at the top of "Since v0.24.1", marked as a fix, `docs/reference.md` and `docs/agents/session-start.md` (the list, the Claude Code version it was read from, when to check it); verify with `make release-check`

## 2. Verify

- [ ] 2.1 `make fmt`, `go vet` for linux and windows, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 2.2 A reviewer who did not build reads the diff against each scenario; the pull request lists the findings and what became of each

## Workflow follow-up

- The pull request that lands the code archives this change.
