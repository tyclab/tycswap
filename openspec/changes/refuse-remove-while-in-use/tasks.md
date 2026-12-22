# Tasks

## 1. Refuse

- [ ] 1.1 Tests first, one per scenario of "Removing an account fails while a session uses one of its logins"; the first four fail on the code before
- [ ] 1.2 The check of its own at both places; verify 1.1 passes, `go test ./internal/lifecycle -run 'Remove|Move|Swap'` passes with `TestLiveSessionBlocksRemove` and the tests of `move` and `swap` unchanged

## 2. Clean up

- [ ] 2.1 Tests first, one per scenario of "Removing an account removes what names it"; each but the fourth fails on the code before
- [ ] 2.2 The cleanup after the span and the active number in the roster write; verify 2.1 passes, and a new test runs a removal and an auto-switch run at once without a deadlock (no test holds the order between these locks today)
- [ ] 2.3 The CHANGELOG entry says what `remove` refuses and removes now; verify with `make release-check`

## 3. Verify

- [ ] 3.1 `make fmt`, `go vet` for linux, windows and darwin, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 3.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each

## Workflow follow-up

- Built after `keep-ended-logins-out-of-new-placement` has landed. The pull request that lands the code archives this change.
