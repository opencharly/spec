package exec

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

// The variables of a venue's commands stand in no command line, which every user of a machine can read: a shell of this
// machine has them as its environment, and every other one reads them on its stdin, at the front of the script.

// variableName is a name a shell can export.
var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// WithEnv is ex with the variables env, a copy of it, on every command it runs. It refuses a name that a shell cannot
// export, a value that holds a NUL byte, and an executor that carries no variables.
func WithEnv(ex spec.DeployExecutor, env map[string]string) (spec.DeployExecutor, error) {
	for name, value := range env {
		if !variableName.MatchString(name) {
			return nil, fmt.Errorf("%q is no name a shell can export", name)
		}
		if strings.ContainsRune(value, 0) {
			return nil, fmt.Errorf("the value of the variable %s holds a NUL byte", name)
		}
	}
	env = maps.Clone(env)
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
