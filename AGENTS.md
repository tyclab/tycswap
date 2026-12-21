# AGENTS.md — tycswap

Go CLI for agent account slots. `tycswap help` and docs/reference.md describe
what users get; the code and its tests hold the credential, session, recovery
and UI contracts.

- Preserve file locks, atomic writes, credential ownership, JSON/exit-code and
  migration contracts. Tests use temporary stores and fake providers, never the
  operator's active logins. Never log credentials or inline session tokens.
- Never use /logout to switch accounts. Use tycswap switch; a new machine gets
  its own login. Read [login ownership](docs/agents/login-ownership.md) before
  export/import, account sharing, refresh or multi-machine recovery work.
- testdata/** contains byte-exact golden fixtures (-text in .gitattributes):
  formatters and line-ending conversion must not rewrite them. Preserve
  go:build/go:embed directives, cgo preambles and licensing.
- Follow go.mod's Go version. Validate with `make fmt`, `go vet ./...`,
  `GOOS=windows go vet ./...` (the tray-only Windows build, `desktop/tray`,
  `internal/testutil` and `internal/release`) and `go test` of what the change
  touches: its packages, and in `internal/cli` only the tests of the files it
  touches (`-run`). The pull request's CI runs the whole suite (Linux/WSL plus
  the Windows tray build). Do not run `go test ./...` or all of `internal/cli`
  locally. `make build` creates a versioned binary.
- Plan behaviour changes under `openspec/changes/`, archive each change in the
  pull request that lands it (creating/updating `openspec/specs/`), and
  validate with `openspec validate --all --strict`.
- A pull request that changes what users get writes one entry at the top of
  `## Since v0.24.1` in CHANGELOG.md and nothing else; its merge releases it
  with a computed version (`make release-check` prints which). Never name a
  version, tag, draft or publish a release by hand. Read
  [releasing](docs/agents/releasing.md).
- Inspect incoming branches and preserve concurrent work. Respect repository
  hooks and merge defaults. Keep private addresses, personal/employer details and
  credentials out of this public repo; use the repo-local identity or noreply email.

Keep code/config comments at or below 20% of nonblank lines; preserve licenses,
tool directives and runtime descriptions. Only the operator may grant a documented,
file-specific exception. See the shared [maintenance policy](https://github.com/tyclab/flakelab/blob/main/docs/agents/maintenance.md)
for exclusions and counting rules. Remove code only with evidence that behavior and
callers are preserved; keep README commands and diagrams aligned with code.

Keep repository-wide instructions here; put task-specific guidance in `docs/agents/`
and link it from this file. README owns human setup and architecture; plans hold open work only.
