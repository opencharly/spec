package spec

import (
	"context"
	"encoding/json"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// observer is a verb as CheckVerbProvider states it: one observation, no verdict (D-ROLE-5).
type observer struct{}

func (observer) Reserved() string { return "observer" }

func (observer) RunVerb(context.Context, CheckContext, *Step) CheckOutput {
	return CheckOutput{ExitStatus: 3, Stdout: "out", Stderr: "err", Observed: Opaque{"bytes": 67}}
}

var _ CheckVerbProvider = observer{}

// What a verb returns satisfies #CheckOutput, and a verdict field does not.
func TestCheckOutputSatisfiesItsDefinition(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concat schema: %v", err)
	}
	ctx := cuecontext.New()
	def := ctx.CompileString(src).LookupPath(cue.ParsePath("#CheckOutput"))
	if !def.Exists() {
		t.Fatal("#CheckOutput is not defined in the shipped schema")
	}
	body, err := json.Marshal(observer{}.RunVerb(context.Background(), nil, nil))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := def.Unify(ctx.CompileBytes(body)).Validate(cue.Concrete(true)); err != nil {
		t.Errorf("%s does not satisfy #CheckOutput: %v", body, err)
	}
	if err := def.Unify(ctx.CompileString(`{status: "pass"}`)).Validate(); err == nil {
		t.Error("#CheckOutput admits a verdict field")
	}
}
