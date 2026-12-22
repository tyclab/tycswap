# Design

## Context

See proposal.md for the motivation. Since v0.42.1 `startCommand` recognises a Claude Code call
whose only argument asks for the version or the help, drops the start trace and launches it with
the arguments and environment as they came in. Everything else is placed, unless the caller
brings its own login.

Measured on Claude Code 2.1.355 with empty home directories and invented credentials:

- A first argument that is exactly a subcommand word is the subcommand to Claude Code too, with
  any further words: `claude doctor foo bar` runs `doctor`. Quotes change nothing, since the
  argument list is the same; a quoted phrase (`"mcp list"`) is one argument and a prompt.
- The one exception found: `--bg` or `--background` behind the word, before a bare `--`, makes
  the call a background session (`claude update --bg hi`). `--bg=hi`, `-b` and `--BG` do not,
  nor does the flag behind a bare `--` or as another option's value. `logs`, `stop`, `kill` and
  `rm` answer `unknown option '--bg'`.
- After some options a subcommand is still recognised by Claude Code (`--model opus mcp`), after
  others not (`--debug mcp`, `-p mcp`). `attach`, `logs`, `stop`, `rm` and `respawn` count only
  as the first word.
- With `CLAUDE_SECURESTORAGE_CONFIG_DIR` on a second credentials folder, `auth status` reports
  that folder's login, and `mcp add --client-secret`, `mcp remove` and `plugin configure` write
  that folder only. Where the variable names a deleted link, a write makes a folder at its path.
- `plugin eval` runs sessions by its documentation (`claude -p` children; `eval init` is
  interactive). `config` is no subcommand in this version: `claude config` is a prompt.

## Goals / Non-Goals

**Goals:**

- The listed subcommands act on the login the caller is on, and work while starts are refused.

**Non-Goals:**

- The subcommands that run or reopen sessions, and `ultrareview`. They stay placed; whether a
  background supervisor keeps its link is not proven and is no part of this change.
- A subcommand after an option. tycswap does not parse Claude Code's options; such a call stays
  placed, which is today's behaviour.
- Moving secrets that earlier calls stored beside a start account's own login.

## Decisions

1. **The first argument, exactly, against a fixed list.** In every form measured but one, the
   background flag of decision 5, such a first word is the subcommand to Claude Code as well.
   Alternative: read Claude Code's own command list at run time; rejected, it costs a process
   start per call and its help text is no interface.
2. **One rule, one path.** The function that recognises the version and help call also
   recognises these, and the call takes the same path: the trace is dropped, the arguments and
   the environment go on as they came in but for a dead link (decision 7), the exit code comes
   back.
3. **`plugin` and `plugins` are placed where any argument is `eval`.** The second word would do
   for `plugin eval`; any position is the safe side for an option in between, and costs only
   that `plugin install eval` stays placed as today.
4. **The list is one place in the code, with its source beside it:** the Claude Code version it
   was read from. A word that a later Claude Code drops becomes a prompt, and its session would
   run unplaced; `config` shows that words go. `docs/agents/session-start.md` says when and how
   to check the list and the flags that open a session from behind a subcommand.
5. **`--bg` or `--background`, exactly, before the first bare `--`, makes the call a start.**
   The flag as another option's value is placed too: tycswap does not parse Claude Code's
   options, and placing is the safe side.
6. **`--account` with such a subcommand is refused, exit 2.** The call acts on the caller's
   login, so `--account 2 -- claude auth login` would sign in another login than the one named.
   The account is not looked up. The version and help call has no login to mistake and stays
   silent.
7. **The variable of a dead session link is left out.** A link is dead where its path holds no
   link or the link leads nowhere. Any other value is the caller's own and stays.

## Risks / Trade-offs

- [A later Claude Code drops a listed word] → decision 4; the cost is one session on the caller's
  login without a link, as before `tycswap start` existed.
- [A later Claude Code lets a listed subcommand, or another flag behind one, open a session] →
  the same check.
- [`auto-mode critique --model mythos` gets the alias as typed, not the model id] → the arguments
  go on as they came in.
- [`auto-mode critique` and a claude.ai call of `mcp` or `plugin` make a request on the caller's
  login] → that is the login the caller asked on; no session starts.
