# Tasks

## 1. Not chosen

- [ ] 1.1 Tests first, one per scenario of "A switch by hand to a named account does not take an ended login"; the first two fail on the code before
- [ ] 1.2 Tests first, one per scenario of "No choice of a target takes an ended login", with one row per auto-switch run; each but the last fails on the code before
- [ ] 1.3 The function of `judge-each-login-by-itself` gets the end date as a second reason and the start's two choices ask it; verify 1.1 and 1.2 pass

## 2. In use

- [ ] 2.1 One table test with a row per scenario of "An ended login in use keeps serving", and a row for a recovered Fable store: each run and each placement gives the answer it gave before; the test passes before and after 1.3

## 3. Shown

- [ ] 3.1 The dashboard row offers neither action for an ended default login; verify with the web package's tests
- [ ] 3.2 `list`, `status` and the TUI: one test per scenario of "The dashboard and the lists show an ended default login", one of them for a disabled account
- [ ] 3.3 The CHANGELOG entry names the refused forced switch; verify with `make release-check`

## 4. Verify

- [ ] 4.1 `make fmt`, `go vet` for linux, windows and darwin, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 4.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each

## Workflow follow-up

- Built after `judge-each-login-by-itself` has landed. The pull request that lands the code archives this change, and the branch `fix/one-login-status` is deleted.
