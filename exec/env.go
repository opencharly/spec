package exec

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

// The variables of a venue's commands reach its shell on stdin, so no value stands in a command line, where every user
// of a machine can read it.

// variableName is a name a shell can export.
var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// WithEnv is ex with the variables env on every command it runs. It refuses a name that a shell cannot export, a value
// that holds a NUL byte, and an executor that carries no variables.
func WithEnv(ex spec.DeployExecutor, env map[string]string) (spec.DeployExecutor, error) {
	for name, value := range env {
		if !variableName.MatchString(name) || strings.ContainsRune(value, 0) {
			return nil, fmt.Errorf("%q is no variable a shell can have", name)
		}
	}
	switch e := ex.(type) {
	case ShellExecutor:
		e.Env = env
		return e, nil
	case *SSHExecutor:
		with := *e
		with.Env = env
		return &with, nil
	case *NestedExecutor:
		with := *e
		with.Env = env
		return &with, nil
	}
	return nil, fmt.Errorf("a venue of the type %T gives a command no variables: %w", ex, errors.ErrUnsupported)
}

// variablesOf are the variables ex gives its commands.
func variablesOf(ex spec.CheckExecutor) map[string]string {
	switch e := ex.(type) {
	case ShellExecutor:
		return e.Env
	case *SSHExecutor:
		return e.Env
	case *NestedExecutor:
		return e.Env
	}
	return nil
}

// exports is the shell text that exports env.
func exports(env map[string]string) string {
	var out strings.Builder
	for _, name := range slices.Sorted(maps.Keys(env)) {
		fmt.Fprintf(&out, "export %s=%s\n", name, shellquote.ShellQuote(env[name]))
	}
	return out.String()
}

// exportsFirst is a script that takes its variables from the front of its stdin, and the input that starts with them.
// It is for a script that is an argument, because stdin is the input's: the shell reads exactly the bytes of the
// variables, and the command reads the rest.
func exportsFirst(env map[string]string, script string, input io.Reader) (string, io.Reader) {
	lines := exports(env)
	if lines == "" {
		return script, input
	}
	return fmt.Sprintf("eval \"$(dd bs=1 count=%d 2>/dev/null)\"\n%s", len(lines), script), io.MultiReader(strings.NewReader(lines), input)
}

// noLiveVariables refuses variables for a command whose script is an argument and whose stdin is not free.
func noLiveVariables(env map[string]string) error {
	if len(env) > 0 {
		return fmt.Errorf("a live command gets no variables: %w", errors.ErrUnsupported)
	}
	return nil
}
