# Tasks

## 1. Leave at once

- [x] 1.1 Tests first in `internal/cli/disablewithdraw_test.go`, one per scenario of "Disabling an account moves its logins away" that is new: sessions on the default login with room elsewhere, a session on the Fable store with Fable room elsewhere, sessions and no room, each with auto-switch on and off, and a recovered session; each fails on the code before
- [x] 1.2 The busy check says whether a recovered session or sessions hold the store, and the withdrawal handles the last; verify 1.1 passes and `go test ./internal/cli -run '^(TestDisableWithdrawsIdleStoresWithAutomaticSwitchingOff|TestDisableParksUnavailableStoresAndPreservesTheirGrants|TestDisableParksOwnedEndpointAndKeepsSavedKey|TestDisableLeavesUnverifiedOAuthOwnershipAlone|TestDisableParkingRollsBackPartialClearAndCanRetry|TestDisableRechecksSourceAfterWaitingForStateLock|TestDisablingAnAccountWithAWipedDefaultLoginKeepsItsStoredLogin)$'` passes unchanged
- [x] 1.3 `TestDisablePreservesInUseStoresAndRetries`, now `TestDisableMovesLoginsUnderSessionsUnlessTheRegistryIsUnreadable`, keeps its unreadable-registry case; its session cases and `TestScheduledWithdrawalAfterLastClientExits` are changed to the new rule where their fixture gives another account known room; the pull request lists each changed assertion
- [x] 1.4 `disable` says for each login what happened, and the log records a login that stayed and why; verify with one test per outcome
- [x] 1.5 Linked Mythos sessions on the Mythos login move at once: one test per scenario of "Disabling an account moves the sessions on its Mythos login", the first with auto-switch off, asserting the session link, the Mythos login in use, the command's line and the log; the dashboard scenario through the dashboard's facade and the TUI's
- [x] 1.6 `list` and the dashboard row: one test per scenario of "A row says that a disabled account is still in use"

- [x] 1.7 Linked sessions of every other model on the Mythos login move at once by their placement: one test per scenario for them, with auto-switch on and off, asserting the session link, the command's line, the log and that no question is asked; `TestDisableMovesMythosSessionsAtOnce` moves its Opus session too

## 2. Sign-in

- [x] 2.1 `go test ./internal/lifecycle -run '^TestDecideSignInBeforeTheBrowser$'` has one row per scenario of "The sign-in decision for a disabled account" and per decision scenario for a disabled account in the `session-start` delta; the disabled case of `internal/lifecycle/ownlogin_test.go` holds today's refusal and changes with it
- [x] 2.2 `TestDisableActiveHint` asserts the new line. A Mythos sign-in of a disabled account stores the login and leaves the Mythos login in use; a renewed default login of a disabled account in use is stored, leaves the login file in use and exits 0; the terminal menu offers the Mythos sign-in; verify with one test each

- [x] 2.3 A login renewed while its disabled account was in use stays stored: `TestRenewedLoginsOfADisabledAccountOutliveTheOldOnes` for a switch by hand, a repeated disable, a scheduled run and an emptied login, each for the default login and the Fable store; the harvest, the Fable store's refresh and an offline switch have their own tests; one test per scenario of "The later sign-in stays stored"

- [x] 2.4 The own login of a disabled account that does not run Mythos is accepted, stored only: the row of `TestDecideSignInBeforeTheBrowser` and the disabled case of `internal/lifecycle/ownlogin_test.go` (stored, not ready as a Mythos login, no start while disabled) turn round, and the terminal menu offers it; the walk's refusal tests use an account whose model list offers neither model

## 3. Shown

- [x] 3.1 `status`, `login --list`, `cvp` and `models --list`, each in text and JSON, and `auto status` in text: one test per scenario of "The account lists mark a disabled account"
- [x] 3.2 The CHANGELOG entry says what `disable` does now; verify with `make release-check`

## 4. Verify

- [x] 4.1 `make fmt`, `go vet ./...` and `GOOS=windows go vet ./...`, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 4.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each

## Workflow follow-up

- The pull request that lands the code archives this change.
