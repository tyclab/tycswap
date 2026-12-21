# Tasks

## 1. One signal

- [ ] 1.1 A table test for the function: one row per scenario of "One signal says that an account's login was rejected" and of "A store's login file without tokens counts as rejected"
- [ ] 1.2 Tests first, one per reader named in those scenarios' outcomes (row, auto-switch run, withdrawal, start, refill): each takes or shows the account wrongly on the code before for the signal it does not read today
- [ ] 1.3 Every reader asks the function; verify 1.1 and 1.2 pass and `grep -rnE 'ReadQuarantine(Entries)?\(|\.TokenDead\(\)' internal --include='*.go' | grep -v _test.go | grep -v '^internal/autoswitch/' | grep -v '^internal/usage/'` lists only the function itself; the pull request names each line that remains and why. One test per reader holds that an identity-conflict entry still keeps its account out

## 2. Cleared where the login is stored

- [ ] 2.1 Tests first, one per scenario of "Storing a new login clears its rejection at once"; the first, second and fourth fail on the code before
- [ ] 2.2 The five places that reset the strike and the Fable login's store path remove the entry; verify 2.1 passes, and a new test takes the roster lock and the state lock in the run's order and in the removal's order in two goroutines without a deadlock (no test holds the order between these locks today)

## 3. Switch by hand

- [ ] 3.1 Tests first, one per scenario of "A switch by hand to a named account does not take a rejected login" and of "A switch by hand that chooses its target skips a rejected login"
- [ ] 3.2 The three switches by hand and the rotation ask the function; the dashboard row hides both actions; verify 3.1 and the web package's tests

## 4. Each login by itself

- [ ] 4.1 Tests first against the fake usage server, one per scenario of "Each login is judged by itself"; the first three fail on the code before
- [ ] 4.2 The collector fetches with the other login and records without touching the strike; verify 4.1 and `go test ./internal/usage ./internal/reporting`
- [ ] 4.3 `list`, `status` and the TUI: one test per scenario of "The lists say that a default login needs a sign-in"
- [ ] 4.4 The CHANGELOG entry names the refused forced switch; verify with `make release-check`

## 5. Verify

- [ ] 5.1 `make fmt`, `go vet` for linux, windows and darwin, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 5.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each
- [ ] 5.3 After the rollout: for one account, the usage tycswap shows equals what a session on its Fable login shows

## Workflow follow-up

- Built after `leave-disabled-accounts-at-once` has landed. The pull request that lands the code archives this change.
