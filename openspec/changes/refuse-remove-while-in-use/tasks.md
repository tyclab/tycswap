# Tasks

## 1. Refuse

- [x] 1.1 Tests first, one per scenario of "Removing an account fails while a session uses one of its logins", "The refusal names what is in use and what frees it", "What counts as a use of a login", "Whose the default login is" and "A use that is likely and not proven stops a removal"; those of a session on the Mythos login, on an ordinary Fable store and on the default login behind another configured account fail on the code before
- [x] 1.2 The check of its own at both places; verify 1.1 passes, `go test ./internal/lifecycle -run 'Remove|Move|Swap'` passes with `TestLiveSessionBlocksRemove` and the tests of `move`, `swap` and `add --slot` unchanged

## 2. Clean up

- [x] 2.1 Tests first, one per scenario of "Removing an account removes what names it", "Nothing recorded by number outlives the account" and "A cleanup that fails leaves the account removed"; each but "Another account stays the active one" and "The Mythos login in use without a session" fails on the code before
- [x] 2.2 The cleanup after the span, and the active number and the release records in it; verify 2.1 passes, and a new test runs a removal and an auto-switch run at once without a deadlock (no test holds the order between these locks today)
- [x] 2.3 The CHANGELOG entry, `docs/reference.md` and the dashboard's guide say what `remove` refuses and removes now; verify with `make release-check`

## 3. Verify

- [x] 3.1 `make fmt`, `go vet` for linux and windows, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [x] 3.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each

## Workflow follow-up

- Built after `keep-ended-logins-out-of-new-placement` has landed. The pull request that lands the code archives this change.
