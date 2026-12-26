package exec

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

// RunCaptureAs is ex.RunCapture as the venue's user name; an empty name is the user the venue runs
// commands as (D-VERB-3). A container's engine runs the command as that user itself, so the image
// needs no sudo. Everywhere else the session changes to it with `sudo -n`, and a venue that does not
// allow that fails the command. The variables of a ShellExecutor go along: sudo is told their names, and has their
// values from the environment.
func RunCaptureAs(ctx context.Context, ex spec.CheckExecutor, script string, name spec.Name) (stdout, stderr string, exit int, err error) {
	if name == "" {
		return ex.RunCapture(ctx, script)
	}
	if n, ok := ex.(*NestedExecutor); ok && isContainerKind(n.Jump.Kind) {
		as := *n
		as.Jump.User, as.Jump.Home = string(name), "" // the engine sets the user's own HOME
		return as.RunCapture(ctx, script)
	}
	sudo := []string{"sudo", "-n", "-u", string(name)}
	if shell, ok := ex.(ShellExecutor); ok && len(shell.Env) > 0 {
		sudo = append(sudo, "--preserve-env="+strings.Join(slices.Sorted(maps.Keys(shell.Env)), ","))
	}
	return ex.RunCapture(ctx, sudoAs(script, string(name), sudo))
}

// sudoAs is the script that runs script as the user name with this sudo, directly when the session already is that
// user. The stop sequence's group signals do not reach a process of another user, so
// proc.SudoScriptLine ends the script's own group from inside.
func sudoAs(script, name string, sudo []string) string {
	return `if [ "$(id -un)" = ` + shellquote.ShellQuote(name) + ` ]; then sh -c ` + shellquote.ShellQuote(script) +
		`; else ` + proc.SudoScriptLine(sudo, "sh", script) + `; fi`
}
