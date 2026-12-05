package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
)

// TestClassHintIsRetired is the C8 guard for opencharly/spec#512: class_hint selected one of the
// cluster's class_fast/class_cheap/class_encrypted storage tiers, deleted by
// opencharly/plugin-substrate#61. The schema must reject an authored hint; on the pre-change tree
// this test fails because #DeployStorage accepts it.
func TestClassHintIsRetired(t *testing.T) {
	v := compileShipped(t)
	ctx := v.Context()
	u := v.LookupPath(cue.ParsePath("#DeployStorage")).Unify(ctx.CompileString(`{name: "data", class_hint: "fast"}`))
	if u.Err() == nil {
		if err := u.Validate(cue.Concrete(false)); err == nil {
			t.Fatal("#DeployStorage accepted class_hint: the retired field must be rejected")
		}
	}
}
