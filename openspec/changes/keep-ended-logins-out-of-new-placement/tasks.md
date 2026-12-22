# Tasks

## 1. Not chosen

- [x] 1.1 Tests first: the function's table gets the end date (past, now, later, none; default, Fable and Mythos login), and one test per scenario of "A switch by hand to a named account takes no rejected or ended login" and "A switch by hand that chooses its target skips a rejected or an ended login" that speaks of an ended login; the refusals and skips fail on the code before
- [x] 1.2 Tests first, one per scenario of "No choice of a target takes an ended login", with one row per auto-switch run, and per changed scenario of `session-start`; each that names a skipped login fails on the code before
- [x] 1.3 `store.LoginHealth` gets the end date as a second reason; the switches by hand, the choices of a target and the start ask for it; verify 1.1 and 1.2 pass

## 2. In use

- [x] 2.1 One test per scenario of "An ended login in use keeps serving": each run and each placement gives the answer it gave before; the tests pass before and after 1.3

## 3. Shown

- [x] 3.1 The dashboard row offers neither action for an ended default login; verify with the web package's tests
- [x] 3.2 `list`, `status` and the TUI: one test per added scenario of "The lists say that a default login needs a sign-in", one of them for a disabled account
- [ ] 3.3 `help`, `docs/reference.md`, `docs/agents/session-start.md`, the dashboard's guide and the CHANGELOG entry, which names the refused forced switch as breaking; verify with `make release-check`

## 4. Verify

- [ ] 4.1 `make fmt`, `go vet` for linux and windows, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 4.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each

## Workflow follow-up

- The pull request that lands the code archives this change, and the branch `fix/one-login-status` is deleted.
