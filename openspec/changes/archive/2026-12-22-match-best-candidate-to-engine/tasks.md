# Tasks

## 1. The default login

- [x] 1.1 Tests first in `internal/cli`, one per scenario of "The dashboard ranks the candidates of the auto-switch run" and "An account left out for a session's model has no rank", which compare the page's labels with what `auto --once --json` takes; "An account allocated to another model", "Sessions of two models", "An account that does not run a session's model" and "No candidate at all" fail on the code before
- [x] 1.2 One function for the allocation rule, called by the scheduled run's candidate filter and by the dashboard's ranking; verify the state document of 1.1 is right and `go test ./internal/cli -run '^TestFableTickSkipsOpusOnlyAllocation$'` passes unchanged
- [x] 1.3 The Auto tab lists a left-out account after the candidates without a rank and a label; verify 1.1 passes, and with the web package's page tests

## 2. The Fable store

- [x] 2.1 Tests first, one per scenario of "The dashboard names the Fable store's next account as its run would take it"; the first and "No account is left" fail on the code before
- [x] 2.2 The dashboard's Fable facade takes the next account from the run's candidate function; verify 2.1 passes
- [x] 2.3 The CHANGELOG entry, `docs/reference.md` and the dashboard's guide say what the labels follow now, and the "Best" button's tooltip no longer says "best candidate"; verify with `make release-check`

## 3. Verify

- [x] 3.1 `make fmt`, `go vet` for linux and windows, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [x] 3.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each

## Workflow follow-up

- Built last. The pull request that lands the code archives this change.
