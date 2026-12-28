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

// RunCaptureAs is ex.RunCapture as the venue's user name, as RunAs is ex.RunWith.
func RunCaptureAs(ctx context.Context, ex spec.CheckExecutor, script string, name spec.Account) (stdout, stderr string, exit int, err error) {
	ex, script = asUser(ex, script, name, proc.SudoScriptLine)
	return ex.RunCapture(ctx, script)
}

// asUser is the venue and the script that run script as name; sudoLine writes the line that asks sudo.
func asUser[V spec.CheckExecutor](ex V, script string, name spec.Account, sudoLine func(sudo []string, shell, script string) string) (V, string) {
	if name == "" {
		return ex, script
	}
	if n, ok := any(ex).(*NestedExecutor); ok && isContainerKind(n.Jump.Kind) {
		as := *n
		as.Jump.User, as.Jump.Home = string(name), "" // the engine sets the user's own HOME
		return any(&as).(V), script
	}
	sudo := []string{"sudo", "-n", "-u", string(name)}
	if shell, ok := any(ex).(ShellExecutor); ok && len(shell.Env) > 0 {
		sudo = append(sudo, "--preserve-env="+strings.Join(slices.Sorted(maps.Keys(shell.Env)), ","))
	}
	return ex, sudoAs(script, string(name), sudoLine(sudo, "sh", script))
}

// sudoAs is the script that runs script as the user name: with sudoLine, or directly when the session already is that
// user. The stop sequence's group signals do not reach a process of another user, so a line of proc.SudoScriptLine
// or proc.SudoScriptInputLine ends the script's own group from inside.
func sudoAs(script, name, sudoLine string) string {
	return `if [ "$(id -un)" = ` + shellquote.ShellQuote(name) + ` ]; then sh -c ` + shellquote.ShellQuote(script) +
		`; else ` + sudoLine + `; fi`
}
