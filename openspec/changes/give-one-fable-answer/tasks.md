# Tasks

## 1. One decider

- [ ] 1.1 A table test in `internal/store` with one row per scenario of "One answer says whether an account runs Fable" and of "The Fable answer reads no stored login", each row also with an unreadable stored login: answer and reason match
- [ ] 1.2 Tests that seed `subscriptionType` without `plan` to get an answer by plan (as `TestModelsForceFable` and the fixture of `internal/cli/fabletick_test.go`) are reseeded with `plan`; the pull request lists them. The decider reads the plan through `RecordPlan`; `FableWithoutLogin`, `FableFromCatalog` and `loginPlan` are removed; verify 1.1 passes and `grep -rnE 'FableWithoutLogin|FableFromCatalog|loginPlan|subscriptionType' internal --include='*.go' | grep -v _test.go` prints nothing
- [ ] 1.3 A test in `internal/reporting`: for the account of "Auto-switch and the list agree", the Fable pool holds it and its `list` row carries the tag
- [ ] 1.4 One test in `internal/cli` renders `list`, `list --json`, the dashboard state, `cvp`, `login --list`, `models --list` and the Opus share for each scenario of "Every surface shows the one Fable answer", and the tray panel's tag, the tray menu and the terminal menu's row for the first
- [ ] 1.5 The chip's tooltip in `internal/web/static/app.js` names the plan for `fableBy: "plan"`; verify with the web package's tests
- [ ] 1.6 The tray's Fable cell: one test per scenario of "The tray shows the Fable cell unless the answer is no"

## 2. The parked store

- [ ] 2.1 Tests first, one per scenario of "A parked Fable store refills from an account that runs Fable"; the first fails on the code before. `TestFableUnmarkParksAndContinuationAloneCannotRefill` holds the rule before this change and is turned round
- [ ] 2.2 The refill's own plan check is removed; verify 2.1 and `go test ./internal/cli ./internal/lifecycle -run 'Parked|Recovered'`
- [ ] 2.3 The CHANGELOG entry names both breaking changes; verify with `make release-check`

## 3. Verify

- [ ] 3.1 `make fmt`, `go vet ./...` and `GOOS=windows go vet ./...`, `go test` of the touched packages and in `internal/cli` the tests of the touched files, `make release-check`, `openspec validate --all --strict`
- [ ] 3.2 Two reviewers who did not build read the diff against each scenario; the pull request lists their findings and what became of each

## Workflow follow-up

- The pull request that lands the code archives this change.
