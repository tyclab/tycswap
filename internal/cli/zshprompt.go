//go:build linux

package cli

import (
	"bytes"
	_ "embed"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/termsafe"
)

//go:embed promptzsh/prompt.zsh
var flakelabPrompts string

//go:embed promptzsh/LICENSE
var flakelabPromptLicense string

var promptLookPath = exec.LookPath
var promptPending string

const zshPromptAdapter = `
mode="$1"; question="$2"; initial="$3"; _PC_PENDING="$4"; shift 4
result=0; answer=""
case "$mode" in
  choose)
    prompt_choose "$question" "$@" || result=130
    answer="$PROMPT_INDEX"
    ;;
  input)
    prompt_input "$question" "$initial" || result=130
    answer="$PROMPT_TEXT"
    ;;
esac
print -rn -- "$_PC_PENDING"$'\0'"$answer"
exit "$result"
`

func zshPromptScript(body string) string {
	return "# " + strings.ReplaceAll(flakelabPromptLicense, "\n", "\n# ") + "\n" + flakelabPrompts + "\n" + body
}

func askTerminal(s ioStreams, title string, choices []string, initial string) (int, string, bool) {
	zsh, err := promptLookPath("zsh")
	if err != nil {
		return askGoMenu(s, title, choices, initial)
	}
	mode := "input"
	if choices != nil {
		mode = "choose"
	}
	args := []string{"-f", "-c", zshPromptScript(zshPromptAdapter), "tycswap-prompt", mode, termsafe.Strip(title), termsafe.Strip(initial), promptPending}
	for _, choice := range choices {
		args = append(args, termsafe.Strip(choice))
	}
	var answer bytes.Buffer
	cmd := exec.Command(zsh, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.in, &answer, s.err
	err = cmd.Run()
	pending, value, valid := strings.Cut(answer.String(), "\x00")
	promptPending = ""
	if valid && pending == "\x1b" {
		promptPending = pending
	}
	if err != nil {
		if e, ok := err.(*exec.ExitError); !ok || e.ExitCode() != 130 {
			fmt.Fprintf(s.err, "Terminal prompt failed: %v\n", err)
		}
		return 0, "", false
	}
	if !valid {
		fmt.Fprintln(s.err, "Terminal prompt returned an invalid answer.")
		return 0, "", false
	}
	if choices == nil {
		return 0, termsafe.Strip(value), true
	}
	index, err := strconv.Atoi(value)
	if err != nil || index < 1 || index > len(choices) {
		fmt.Fprintln(s.err, "Terminal prompt returned an invalid selection.")
		return 0, "", false
	}
	return index - 1, "", true
}

// showMenuCommand echoes the command before it runs; every word is stripped
// of control characters first, so a stored address cannot drive the terminal.
func showMenuCommand(s ioStreams, args []string) {
	words := []string{"tycswap"}
	for _, word := range args {
		words = append(words, termsafe.Strip(word))
	}
	if zsh, err := promptLookPath("zsh"); err == nil {
		cmd := exec.Command(zsh, append([]string{"-f", "-c", zshPromptScript("prompt_ran \"$@\""), "tycswap-prompt"}, words...)...)
		cmd.Stderr = s.err
		if cmd.Run() == nil {
			return
		}
	}
	fmt.Fprintln(s.err, "→ "+menuCommandLine(args))
}

// posixQuote wraps s in POSIX single quotes, rendering each embedded single
// quote as close-quote, escaped quote, reopen-quote.
func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
