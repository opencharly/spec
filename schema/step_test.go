package schema_test

import (
	"slices"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

// TestStepArms holds the Go codec's key sets equal to #StepAlt's arms, and checks that #Step
// accepts each intent and refuses what no arm writes.
func TestStepArms(t *testing.T) {
	conc, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(conc)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	labels := func(paths ...string) []string {
		var out []string
		for _, path := range paths {
			it, err := v.LookupPath(cue.ParsePath(path)).Fields(cue.Optional(true))
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			for it.Next() {
				out = append(out, it.Selector().Unquoted())
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	for keyword, want := range map[spec.StepKeyword][]string{
		spec.KwRun:          labels("#RunCommand", "#RunRender"),
		spec.KwCheck:        labels("#CheckFields", "#DeploymentPhase"),
		spec.KwHarnessCheck: labels("#StepAlt.harness_check"),
		spec.KwHarnessRun:   labels("#StepAlt.harness_run"),
	} {
		got := slices.Clone(spec.StepArmKeys[keyword])
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: Go writes %v, the schema %v", keyword, got, want)
		}
	}

	step := v.LookupPath(cue.ParsePath("#Step"))
	accepted := func(src string) error {
		return step.Unify(ctx.CompileString(src)).Validate(cue.Concrete(true))
	}
	for _, src := range []string{
		`{run: "a", command: "touch /a", guard: {creates: "/a"}}`,
		`{run: "a", command: "touch /a", guard: {creates: "/a"}, scope: "user"}`,
		`{run: "a", render: {schema: "x", config: {a: 1}, out: "/etc/a"}, guard: {creates: "/a"}, scope: "system"}`,
		`{check: "a", command: "true"}`,
		`{harness_check: "a"}`,
		`{harness_run: "a"}`,
	} {
		if err := accepted(src); err != nil {
			t.Errorf("%s: refused: %v", src, err)
		}
	}
	for _, src := range []string{
		`{run: "a", command: "true"}`,
		`{run: "a", mkdir: "/a", guard: {unless: "true"}}`,
		`{"agent-check": "a"}`,
		`{include: "a"}`,
		`{run: "a", command: "touch /a", guard: {creates: "/a"}, scope: "root"}`,
		`{check: "a", command: "true", scope: "user"}`,
		`{harness_run: "a", scope: "user"}`,
	} {
		if accepted(src) == nil {
			t.Errorf("%s: accepted", src)
		}
	}
}
