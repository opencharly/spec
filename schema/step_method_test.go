package schema_test

import (
	"encoding/json"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/spec/internal/schematest"
	"github.com/opencharly/spec/spec"
)

// TestStepMethodShapes holds the `step` host method's request and reply to DESIGN.cue's
// #StepInput and #StepOutput (D-PROTO-15): it validates a request and a reply against the CUE
// definitions, decodes the reply into the generated Go type, and refuses what DESIGN does not
// write — a venue on the request, an outcome word DESIGN lacks, a step position of zero. It does
// not compile on a tree without schema/step_method.cue, because spec.StepOutput is generated
// from it.
func TestStepMethodShapes(t *testing.T) {
	root := schematest.Compile(t)
	ctx := cuecontext.New()
	input := root.LookupPath(cue.ParsePath("#StepInput"))
	output := root.LookupPath(cue.ParsePath("#StepOutput"))

	const request = `{node: "web", step: [{check: "probe", command: "true"}]}`
	if err := input.Unify(ctx.CompileString(request)).Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("the request DESIGN writes was refused: %v", err)
	}

	const reply = `{result: [
		{step: 1, outcome: "passed", observed: {exit_status: 0, stdout: "ok"}},
		{step: 2, outcome: "failed", message: "exit status 1", observed: {exit_status: 1}},
		{step: 3, outcome: "skipped", message: "cancelled"},
		{step: 4, outcome: "failed", error: {code: "unavailable", message: "no answer", identity: "web"}},
	]}`
	v := output.Unify(ctx.CompileString(reply))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("the reply DESIGN writes was refused: %v", err)
	}
	var got spec.StepOutput
	if err := v.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Result) != 4 || got.Result[1].Outcome != "failed" || got.Result[1].Message != "exit status 1" || got.Result[2].Step != 3 {
		t.Fatalf("decoded reply loses a field: %+v", got)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var back spec.StepOutput
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the Go type does not round-trip its own JSON %s: %v", raw, err)
	}
	if e := back.Result[3].Error; e == nil || e.Code != "unavailable" || e.Identity != "web" || back.Result[0].Error != nil {
		t.Fatalf("the error of a step is lost: %+v", back)
	}

	for name, invalid := range map[string]string{
		"a request without steps":        `{node: "web"}`,
		"a request with a venue":         `{node: "web", step: [], venue: "ssh"}`,
		"a request with a phase":         `{node: "web", step: [], phase: "deploy"}`,
		"a request without a node":       `{step: []}`,
		"a request whose node is no ref": `{node: "Not A Ref", step: []}`,
	} {
		if err := input.Unify(ctx.CompileString(invalid)).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s: the schema accepted %s", name, invalid)
		}
	}
	for name, invalid := range map[string]string{
		"a reply without results":      `{}`,
		"an outcome DESIGN lacks":      `{result: [{step: 1, outcome: "errored"}]}`,
		"a step position of zero":      `{result: [{step: 0, outcome: "passed"}]}`,
		"a verdict without a step":     `{result: [{outcome: "passed"}]}`,
		"a verdict without an outcome": `{result: [{step: 1}]}`,
		"an error of no known code":    `{result: [{step: 1, outcome: "failed", error: {code: "odd", message: "x"}}]}`,
		"an undeclared verdict field":  `{result: [{step: 1, outcome: "passed", detail: "x"}]}`,
	} {
		if err := output.Unify(ctx.CompileString(invalid)).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s: the schema accepted %s", name, invalid)
		}
	}
}
