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
- Two exceptions were found, both options behind the word. `--bg` or `--background` makes the
  call a background session (`claude update --bg hi`), and `-p` or `--print` with no further
  positional argument a print session (`claude doctor -p`). `--bg=hi`, `-b` and `--BG` do not,
  nor does the flag as another option's value. `logs`, `stop`, `kill` and `rm` refuse both.
- Behind a bare `--` these options are plain arguments, unless that `--` is itself an option's
  value: `claude update --name -- --bg x` and `claude doctor -m -- --bg x` are background
  launches.
- The 53 options of decision 5 keep Claude Code in the subcommand in each form tried, but for
  `-m` before a `--` as above. The runs, some other options for comparison included: behind
  `update`, `doctor`, `mcp`, `auth` and `purge`, alone, with a value and with `--help` (855);
  behind `doctor`, `mcp` and `auth`, twice and directly before `-- --bg x` and `-- -p` (495),
  and the long ones as `--option=x` (423). Source of these three points: lead's probe and
  second review, 2026-12-22.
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

1. **The first argument, exactly, against a fixed list.** In every form measured, but for the
   options of decision 5, such a first word is the subcommand to Claude Code as well.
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
   to check it.
5. **An option that is not on a list of these subcommands' own makes the call a start.** The
   list names what is known to stay in the subcommand, so an option nobody tried is placed, the
   safe side. The alternative, a list of the options that open a session, was built first with
   `--bg` and missed `-p`. Left off on purpose: the options that the main program has too
   (`--model`, `--debug`, `--verbose`), those of `plugin eval`, and combined short options. A
   long option counts as `--option=value` too. A `--` directly behind an argument that begins
   with `-` can be its value and does not end the options; it is not an option itself, so
   `mcp add srv --scope=user -- npx pkg` stays a subcommand. `docs/agents/session-start.md`
   says how an option joins the list.
6. **`--account` with such a subcommand is refused, exit 2.** The call acts on the caller's
   login, so `--account 2 -- claude auth login` would sign in another login than the one named.
   The account is not looked up. The version and help call has no login to mistake and stays
   silent.
7. **The variable of a dead session link is left out.** A link is dead where its path holds no
   link or the link leads nowhere. Any other value is the caller's own and stays.

## Risks / Trade-offs

- [A later Claude Code drops a listed word] → decision 4; the cost is one session on the caller's
  login without a link, as before `tycswap start` existed.
- [A later Claude Code lets a listed subcommand, or a listed option behind one, open a session]
  → the same check.
- [A subcommand's own option that is not on the list, such as `--model` of `auto-mode critique`,
  is placed] → that is what happened to every call before this change.
- [`auto-mode critique` and a claude.ai call of `mcp` or `plugin` make a request on the caller's
  login; `mcp serve` may do so for its client, which is not proven] → that is the login the caller
  asked on; no session starts.
