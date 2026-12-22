# Tasks

## 1. One signal

- [x] 1.1 A table test for the function: one row per scenario of "One signal says that an account's login was rejected", of "An identity conflict keeps its effect" and of "A store's login file without tokens counts as rejected"
- [x] 1.2 Tests first, one per reader named in those scenarios' outcomes (row, auto-switch run, withdrawal, move of the idle default login, refill): each takes or shows the account wrongly on the code before for the signal it does not read today
- [x] 1.3 Every reader asks the function; verify 1.1 and 1.2 pass and `grep -rnE 'ReadQuarantine(Entries|Fingerprints)?\(|\.TokenDead\(\)' internal --include='*.go' | grep -v _test.go | grep -v '^internal/autoswitch/' | grep -v '^internal/usage/'` lists only the function's file; the pull request names each line that remains and why. One test per reader holds that an identity-conflict entry still keeps its account out
- [x] 1.4 The dry run passes over the entries a real run removes, and the move of the idle default login gets candidates the function has filtered; one test for each

## 2. Cleared where the login is stored

- [x] 2.1 Tests first, one per scenario of "Storing a new login clears its rejection at once" and of "The rejection is gone before the new login is used"; those with auto-switch off, the import and the disabled account's fail on the code before
- [x] 2.2 The five places that reset the strike and the Fable login's store path remove the entry; verify 2.1 passes, and a new test takes the roster lock and the state lock in the run's order and in the removal's order in two goroutines without a deadlock (no test holds the order between these locks today)
- [x] 2.3 A strike ends with the login that drew it: one test per scenario of "A rejection does not pass to the next login"

## 3. Switch by hand

- [x] 3.1 Tests first, one per scenario of "A switch by hand to a named account does not take a rejected login" and of "A switch by hand that chooses its target skips a rejected login"
- [x] 3.2 The three switches by hand and the rotation ask the function; the dashboard row hides both actions; verify 3.1 and the web package's tests
- [x] 3.3 The row's login state carries `rejected`, in the key list and the golden files; the web package's tests hold both exceptions of the scenario "The dashboard row", and one test holds the field against the refusal of the switch by hand

## 4. Each login by itself

- [x] 4.1 Tests first against the fake usage server, one per scenario of "Each login is judged by itself" and of "A fetch with another login leaves the default login rejected"; the first three fail on the code before
- [x] 4.2 The collector fetches with the other login and records without touching the strike, and a scheduled run reads one due account so; verify 4.1 and `go test ./internal/usage ./internal/reporting`
- [x] 4.3 `list`, `status` and the TUI: one test per scenario of "The lists say that a default login needs a sign-in"
- [x] 4.4 `help.go`, `docs/reference.md` and the CHANGELOG entry, which names the refused forced switch; verify with `make release-check`

## 5. Verify

- [x] 5.1 `make fmt`, `go vet` for linux and windows, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 5.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each
- [ ] 5.3 After the rollout: for one account, the usage tycswap shows equals what a session on its Fable login shows

## Workflow follow-up

- `leave-disabled-accounts-at-once` landed in v0.38.0. The pull request that lands the code archives this change.
