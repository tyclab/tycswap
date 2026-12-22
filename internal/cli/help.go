//go:build linux

// help.go — the main parser's usage / description / options / epilog text.
// The epilog ends with the note that the original flag spellings keep working;
// TestHelpFlag checks for it.
//
// The command list and epilog began as the Python strings, with %(prog)s
// rendered as the resolved program name, and carry tycswap's own commands; the
// visible options block lists only the non-suppressed flags (the legacy --flag
// group stays hidden).
package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/tyclab/tycswap/internal/version"
)

// usageLine is argparse's `usage=` for the main parser.
func usageLine(prog string) string {
	return "usage: " + prog + " <command> [args] [options]"
}

// mainDescription is the RawDescription help body, verbatim. Every
// literal "tycswap" is a %(prog)s slot, including the purge line's "remove all
// tycswap data", which names the program the user invoked.
const mainDescription = `Multi-Account Switcher for Claude Code, Codex and Antigravity (agy)

Commands:
  tycswap                            interactive menu (the tray can stay open)
  tycswap menu [SECTION]             every command through guided screens
  tycswap help                       show this help
  tycswap list                       list managed accounts
  tycswap status                     show current account
  tycswap switch                     rotate to the next account
  tycswap switch <num|email>         switch to a specific account
  tycswap add                        add the current account
  tycswap add --login [--switch]     log another account in beside the live one
                                   (claude auth login), then store it
  tycswap add-token [TOKEN|-]        register a setup-token or API key
  tycswap add-token --base-url URL   register an API key for another endpoint
  tycswap remove <num|email>         remove an account
  tycswap disable <num|email>        exclude a Claude account; its logins and sessions move away
  tycswap enable <num|email>         allow a disabled Claude account to be selected
  tycswap start [-- command args]    launch once on a start account's own login
  tycswap start --mythos [--account ID]  start an independent Mythos session
  tycswap start --next mythos|clear  set or clear Mythos for the next bare Claude start
  tycswap start --next show          print mythos or none for the next bare Claude start
  tycswap start --allow|--disallow ID remove or set the no-start mark (--list lists)
  tycswap use <mythos|fable|default> [--session ID]  move a linked session to that login
  tycswap cvp [--check [ID]]         show, or check now, each account's CVP grant and models
  tycswap models --list | ID SET     show or choose the account's preferred models
  tycswap models ID --force F        make an account serve mythos, fable, both or none
  tycswap fable --login              the same as tycswap login --lineage fable
  tycswap login [ID] [--lineage L]   sign in, one after another, every login that needs it
  tycswap login --list [--json]      each account's default, Fable and Mythos login
  tycswap alias <num|email> <name>   set a short alias for an account
  tycswap alias <num|email> --unset  remove an account's alias
  tycswap alias                      list all aliases
  tycswap swap <a> <b>               exchange two accounts' slot numbers
  tycswap move <a> <slot>            assign an account to a slot (swaps if taken)
  tycswap auto                       auto-switch when nearing rate limits
  tycswap auto on|off|status         turn auto-switch on or off, or show which
  tycswap config [set KEY VALUE]     show or change settings (settings.json)
  tycswap export <path>              export accounts
  tycswap import <path>              import accounts
  tycswap tui                        interactive dashboard in the terminal
  tycswap watch                      dashboard, opened on the live watch page
  tycswap web                        browser dashboard on 127.0.0.1
  tycswap app                        the same dashboard as a tray app, in the foreground
  tycswap upgrade                    self-upgrade to latest
  tycswap purge                      remove all tycswap data
  tycswap migrate [--dry-run]        copy the claude-swap store into this one, once

Codex (ChatGPT) accounts:
  tycswap codex list                 list Codex accounts and usage
  tycswap codex status               show the account codex is running as
  tycswap codex switch               rotate to the next Codex account
  tycswap codex switch <num|email>   switch to a specific Codex account
  tycswap codex add                  store the current Codex login
  tycswap codex login                run ` + "`codex login`" + `, then store it
  tycswap codex remove <num|email>   remove a Codex account
  tycswap codex alias <num> <name>   set a short alias (--unset to clear)
  tycswap codex disable|enable <n>   hold out of / return to auto-rotation
  tycswap codex swap <a> <b>         exchange two Codex slot numbers
  tycswap codex move <a> <slot>      assign a Codex account to a slot
  tycswap codex export <path>        export Codex accounts
  tycswap codex import <path>        import Codex accounts
  tycswap codex purge                remove all tycswap Codex data
  tycswap codex --help               full Codex help

Antigravity (agy) accounts:
  tycswap agy list                   list Agy accounts and usage
  tycswap agy status                 show the account agy is running as
  tycswap agy switch                 rotate to the next Agy account
  tycswap agy switch <num|email>     switch to a specific Agy account
  tycswap agy add                    store the current Agy login
  tycswap agy login                  run ` + "`agy login`" + `, then store it
  tycswap agy remove <num|email>     remove an Agy account
  tycswap agy alias <num> <name>     set a short alias (--unset to clear)
  tycswap agy disable|enable <n>     hold out of / return to auto-rotation
  tycswap agy swap <a> <b>           exchange two Agy slot numbers
  tycswap agy move <a> <slot>        assign an Agy account to a slot
  tycswap agy export <path>          export Agy accounts
  tycswap agy import <path>          import Agy accounts
  tycswap agy purge                  remove all tycswap Agy data
  tycswap agy --help                 full Agy help

Aliases: ls=list  rm=remove  update=upgrade`

// mainEpilog is the RawDescription epilog, verbatim.
const mainEpilog = `Flags combine with subcommands:
  tycswap switch --strategy best           # the account the account order ranks first
  tycswap switch --strategy next-available # rotate, skipping accounts at a limit
  tycswap switch user@example.com
  tycswap list --json
  tycswap add --slot 3                      # add to a specific slot
  tycswap add --login --alias work          # second account, the live one untouched
  tycswap add --login --switch -- --email me@example.com
                                          # log in, store, make it live
  tycswap add-token --email me@example.com # prompts for the token (or pipe it: add-token -)
  tycswap add-token --base-url https://gateway.example.com --email gw@example.com
                                          # a gateway's key: a switch to it sets
                                          # ANTHROPIC_BASE_URL in Claude Code's settings
  tycswap auto on --if-unset                # turn auto-switch on unless already set
  tycswap auto --once                       # single auto-switch tick (cron-friendly)
  tycswap config set autoswitch.sevenDayThreshold 92
  tycswap codex list --token-status         # Codex token expiry (never the token)
  tycswap codex list --json --skip-api      # machine-readable, no network
  tycswap agy list                          # Antigravity 5h / weekly / Claude/GPT usage

The original flag spellings (tycswap --switch, tycswap --list, ...) keep working.`

// visibleOptions is the --help options block for the non-suppressed flags. The legacy --flag group is hidden, so it never
// appears here — the help tests' substring check relies on this.
const visibleOptions = `options:
  -h, --help            show this help message and exit
  --version             show program's version number and exit
  --debug               Enable debug logging
  --token-status        Show OAuth token expiry state (use with 'list')
  --json                Emit machine-readable JSON to stdout (use with 'list',
                        'status', or 'switch')
  --strategy {best,next-available}
                        With bare 'switch': best takes the account
                        autoswitch.strategy ranks first, next-available the
                        next one not at a limit; both count the windows
                        auto-switch counts
  --slot NUM            Specify slot number when adding account (use with 'add'
                        or 'add-token')
  --email EMAIL         Email address for the account (use with 'add-token')
  --base-url URL        With 'add-token': the endpoint the API key is for; a
                        switch to the account writes it and the key into
                        Claude Code's settings.json, a switch away restores them
  --account NUM|EMAIL   Limit export to one account (use with 'export')
  --alias NAME          Set a short display alias for the account (use with
                        'add')
  --login               With 'add': run 'claude auth login' in a scratch
                        profile and store that account; the live login is
                        untouched. Args after '--' go to the login
                        (--email EMAIL, --sso; --console makes an API key,
                        which add refuses: use 'add-token')
  --switch              With 'add --login': switch to the new account after
                        storing it
  --lineage {default,fable,mythos}
                        With 'add --login': store the account's independent
                        sign-in for the selected credential store
  --store {default,fable,mythos}
                        With 'switch': fable switches the Fable store, to an
                        account (switch --store fable <num|email>) or off
  --if-idle             Select an enrolled Fable login only when its store is idle
                        Select the Mythos login with switch --store mythos <num|email>.
  --empty               With 'switch --store fable': turn the Fable store off
  --force               Overwrite existing accounts during import; with
                        'switch <num|email>', activate without backing up first;
                        a login that was rejected or has ended is refused with
                        or without it: sign it in again with 'login ID'
  -y, --yes             With 'switch <num|email>' onto an API-key account:
                        answer the confirmation (for scripts)
  --full                Include full ~/.claude.json in export`

// renderMainHelp writes the full --help text and returns exit 0.
func renderMainHelp(prog string, out io.Writer) int {
	rep := func(s string) string { return strings.ReplaceAll(s, "tycswap", prog) }
	fmt.Fprintln(out, rep(usageLine(prog)))
	fmt.Fprintln(out)
	fmt.Fprintln(out, rep(mainDescription))
	fmt.Fprintln(out)
	fmt.Fprintln(out, visibleOptions)
	fmt.Fprintln(out)
	fmt.Fprintln(out, rep(mainEpilog))
	return 0
}

// renderVersion writes "<prog> <version>" (v stripped) and returns 0.
func renderVersion(prog string, out io.Writer) int {
	fmt.Fprintf(out, "%s %s\n", prog, version.Display())
	return 0
}
