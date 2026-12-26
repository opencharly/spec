package proc

import (
	"strings"

	"github.com/opencharly/spec/shellquote"
)

// SudoScript returns the argv that runs script as root through sudo so that the stop sequence
// still ends everything the script starts. The stop sequence signals the process group from the
// caller's identity, which cannot reach processes that run as root, and sudo relays a SIGTERM only
// to the one command it runs. So the command sudo runs is a root shell that runs script as its
// child and, when sudo relays it the SIGTERM, ends its own process group: the script and every
// process the script started. The script's exit status is the argv's exit status.
//
// sudo is the sudo invocation (for example {"sudo", "-n"} or {"sudo", "-n", "-u", "svc"}); shell
// is the interpreter for both the relay and the script ("sh" or "bash").
func SudoScript(sudo []string, shell, script string) []string {
	return sudoScript(sudo, shell, script, "", "")
}

// sudoScript is SudoScript with what stands before the relay and what its child's stdin is. A shell gives a child it
// does not wait for an empty stdin, unless its command says otherwise.
func sudoScript(sudo []string, shell, script, before, stdin string) []string {
	relay := before + "trap 'trap - TERM; kill -TERM 0' TERM; " + shell + ` -c "$1"` + stdin + ` & wait $!`
	argv := make([]string, 0, len(sudo)+5)
	argv = append(argv, sudo...)
	return append(argv, shell, "-c", relay, "charly-sudo-script", script)
}

// SudoScriptLine is SudoScript as one shell command line, each word quoted, for a caller that
// hands a command string to a shell (an executor's RunCapture).
func SudoScriptLine(sudo []string, shell, script string) string {
	return quotedLine(SudoScript(sudo, shell, script))
}

// SudoScriptInputLine is SudoScriptLine for a script that reads the stdin of the line.
func SudoScriptInputLine(sudo []string, shell, script string) string {
	return quotedLine(sudoScript(sudo, shell, script, "exec 3<&0; ", " <&3 3<&-"))
}

func quotedLine(argv []string) string {
	words := make([]string, len(argv))
	for i, w := range argv {
		words[i] = shellquote.ShellQuote(w)
	}
	return strings.Join(words, " ")
}
