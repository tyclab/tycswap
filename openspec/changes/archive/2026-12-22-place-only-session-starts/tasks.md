# Tasks

## 1. The call that is no start

- [x] 1.1 Tests first in `internal/cli`, one per scenario of "A call for Claude Code's version or help is no start": the arguments and environment the command gets, the exit code, no session link, the next-start request, no line in the log, no output of tycswap; "The version is asked", "The help is asked" and "Every start is refused" fail on the code before, the other two pass before and after
- [x] 1.2 One function says whether a resolved command is such a call; the start command runs it once the command is resolved, drops the start trace that began, and reads nothing of the next-start request, the store and the settings; verify 1.1 passes and `go test ./internal/cli -run '^(TestStartRowsThatStay|TestNoFableLoginNoChange)$'` passes unchanged
- [x] 1.3 The CHANGELOG entry at the top of "Since v0.24.1" and `docs/reference.md` say that these calls are no start; verify with `make release-check`

## 2. Verify

- [x] 2.1 `make fmt`, `go vet` for linux and windows, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [x] 2.2 A reviewer who did not build reads the diff against each scenario; the pull request lists the findings and what became of each

## Workflow follow-up

- The pull request that lands the code archives this change.
