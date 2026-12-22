package schemacompose

import (
	"testing"
	"testing/fstest"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// TestAModuleWithInnerNodesIsEvaluatedAlone pins the value of the placeholder of a field name (D-SCH-12).
// A definition that names inner nodes by it, beside fields of its own, is one that a plugin's module can
// state without core: its fields keep their types, and it admits no inner node until core composes one.
func TestAModuleWithInnerNodesIsEvaluatedAlone(t *testing.T) {
	module := fstest.MapFS{"schema/lamp.cue": {Data: []byte(`import "github.com/opencharly/spec/schema"

#Lamp: {
	description!: string
	bulb?: int
	[schema.#InnerCandyName]: #Lamp
}
`)}}
	ctx := cuecontext.New()
	v, err := ServedSchema(ctx, module, "schema")
	if err != nil {
		t.Fatal(err)
	}
	lamp := v.LookupPath(cue.ParsePath("#Lamp"))
	if err := lamp.Validate(); err != nil {
		t.Fatalf("the definition alone: %v", err)
	}
	for body, valid := range map[string]bool{
		`{"description":"d"}`:                             true,
		`{"description":"d","bulb":1}`:                    true,
		`{"description":"d","bulb":"one"}`:                false,
		`{"description":"d","shade":{"description":"i"}}`: false,
	} {
		err := lamp.Unify(ctx.CompileString(body)).Validate(cue.Concrete(true))
		if (err == nil) != valid {
			t.Errorf("%s: %v, want valid=%v", body, err, valid)
		}
	}
}
