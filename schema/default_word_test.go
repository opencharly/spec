package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// DESIGN D-DEF-1 reaches every schema shape: a `defaults` map, a `has_default` flag beside a
// `default`, a `default` word standing for the absent value, and an `env_default` map are each the
// forbidden spelling, and git's "default branch" is named for what it is (opencharly/spec#501). Each
// rejection below FAILS on the unmodified tree, where the old spelling was declared.
func TestDefaultIsWrittenDefaultOnly(t *testing.T) {
	v := compileShipped(t)
	ctx := cuecontext.New()
	check := func(def, lit string) error {
		u := v.LookupPath(cue.ParsePath(def)).Unify(ctx.CompileString(lit))
		if u.Err() != nil {
			return u.Err()
		}
		return u.Validate(cue.Concrete(false))
	}
	for _, c := range []struct{ def, lit string }{
		{"#CLIArg", `{prop: "p", name: "n", type: "string", default: "x"}`},
		{"#WorkflowInputRequest", `{step: "s", prompt: "p", default: {k: "v"}}`},
		{"#DeployStorage", `{name: "data", access: "single-writer"}`},
		{"#DesktopWindow", `{placement: "tile"}`},
		{"#DesktopWindow", `{}`},
		{"#ResolvedPod", `{env: {LOG_LEVEL: {default: "info"}}}`},
		{"#GitCache", `{head_branch: {"https://example/r": {value: "main", resolved: "2026-12-03T00:00:00Z"}}}`},
	} {
		if err := check(c.def, c.lit); err != nil {
			t.Errorf("%s %s rejected: %v", c.def, c.lit, err)
		}
	}
	for _, c := range []struct{ def, lit string }{
		{"#CLIArg", `{prop: "p", name: "n", type: "string", default: "x", has_default: true}`},
		{"#WorkflowInputRequest", `{step: "s", prompt: "p", defaults: {k: "v"}}`},
		{"#DeployStorage", `{name: "data", access: "default"}`},
		{"#DesktopWindow", `{placement: "default"}`},
		{"#ResolvedPod", `{env_default: {LOG_LEVEL: "info"}}`},
		{"#GitCache", `{default_branches: {}}`},
	} {
		if err := check(c.def, c.lit); err == nil {
			t.Errorf("%s %s must be rejected", c.def, c.lit)
		}
	}
}
