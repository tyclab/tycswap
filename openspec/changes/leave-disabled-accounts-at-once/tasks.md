# Tasks

## 1. Leave at once

- [ ] 1.1 Tests first in `internal/cli/disablewithdraw_test.go`, one per scenario of "Disabling an account moves its logins away" that is new: sessions on the default login with room elsewhere, a session on the Fable store with Fable room elsewhere, sessions and no room, each with auto-switch on and off; each fails on the code before
- [ ] 1.2 The busy check says whether a start, a recovered session or sessions hold the store, and the withdrawal handles the last; verify 1.1 passes and `go test ./internal/cli -run '^(TestDisableWithdrawsIdleStoresWithAutomaticSwitchingOff|TestDisableParksUnavailableStoresAndPreservesTheirGrants|TestDisableParksOwnedEndpointAndKeepsSavedKey|TestDisableLeavesUnverifiedOAuthOwnershipAlone|TestDisableParkingRollsBackPartialClearAndCanRetry|TestDisableRechecksSourceAfterWaitingForStateLock|TestDisablingAnAccountWithAWipedDefaultLoginKeepsItsStoredLogin)$'` passes unchanged
- [ ] 1.3 `TestDisablePreservesInUseStoresAndRetries` keeps its start-hold and unreadable-registry cases; its session cases and `TestScheduledWithdrawalAfterLastClientExits` are changed to the new rule where their fixture gives another account known room; the pull request lists each changed assertion
- [ ] 1.4 `disable` says for each login what happened, and the log records a login that stayed and why; verify with one test per outcome
- [ ] 1.5 Linked sessions on the Mythos login move at once: one test per scenario of "Disabling an account moves the sessions on its Mythos login", the first with auto-switch off, asserting the session link, the Mythos login in use, the command's line and the log; the dashboard scenario through the dashboard's facade
- [ ] 1.6 `list` and the dashboard row: one test per scenario of "A row says that a disabled account is still in use"

## 2. Sign-in

- [ ] 2.1 `go test ./internal/lifecycle -run '^TestDecideSignInBeforeTheBrowser$'` has one row per scenario of "The sign-in decision for a disabled account"
- [ ] 2.2 `TestDisableActiveHint` asserts the new line. A Mythos sign-in of a disabled account stores the login and leaves the Mythos login in use; a renewed default login of a disabled account in use is stored, leaves the login file in use and exits 0; the terminal menu offers the Mythos sign-in; verify with one test each

## 3. Shown

- [ ] 3.1 `status`, `login --list`, `cvp` and `models --list`, each in text and JSON, and `auto status` in text: one test per scenario of "The account lists mark a disabled account"
- [ ] 3.2 The CHANGELOG entry says what `disable` does now; verify with `make release-check`

## 4. Verify

- [ ] 4.1 `make fmt`, `go vet` for linux, windows and darwin, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 4.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each

## Workflow follow-up

- Built after `give-one-fable-answer` has landed. The pull request that lands the code archives this change.
