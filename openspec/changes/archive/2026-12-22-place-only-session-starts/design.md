# Design

## Context

See proposal.md for the motivation. On v0.42.0 `tycswap start` begins the trace that becomes the
start line of the log, resolves its command, and then places the call. Nothing on that path reads
the arguments for whether a session opens.

Measured on Claude Code 2.1.355 with an empty home directory: `--version`, `-v`, `-V`, `--help`
and `-h` as the only argument each print and exit 0, and create no file. So these calls read no
login and write nothing.

## Goals / Non-Goals

**Goals:**

- The five calls run as if `tycswap start` were not in between.

**Non-Goals:**

- Claude Code's subcommands (`mcp`, `auth`, `update`, `doctor` and the others). They open no
  session either, but some act on a login, and which login that should be is the owner's decision.
  They stay placed as before.
- The dashboard's version probe. It asks the `claude` on the path, and that call is right once the
  start command handles it.

## Decisions

1. **The only argument, not any argument.** tycswap does not parse Claude Code's command line. In
   another position `--help` or `-v` can be the value of an option or follow a subcommand, and a
   call with a further argument can open a session. With the argument alone, no call that opens a
   session can match. Alternative: any occurrence before `--`; rejected, because a wrong match
   would launch a session on the caller's login without a link.
2. **Without the trace and before the store.** The call is recognised once the command is resolved
   and known to be Claude Code. The trace that began is dropped, and nothing of the next-start
   request, the store or the settings is read. So it leaves no line and cannot be refused for a
   reason that concerns starts.
   Alternative: place it and suppress the line; rejected, because the call would still take a link
   and fail where starts are refused.
3. **The caller's environment as it came in.** No variable of a start is set or cleared, since no
   session and no hook follows.
4. **`--account` is not read.** With one of the five arguments nothing starts, so the named
   account is not checked. `--mythos` with a command is refused as before, ahead of this.

## Risks / Trade-offs

- [A future Claude Code gives one of the five arguments another meaning] → the test of the real
  call in the live check; the list is one place in the code.
- [A program that asks `claude --version --something`] → still placed and logged; accepted, no
  such call is known.
