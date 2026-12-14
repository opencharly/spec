package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// TestClassHintIsRejected proves #DeployStorage refuses an authored class_hint: the provisioner is
// the workload's placement.storage, else the cluster's storage.name.
func TestClassHintIsRejected(t *testing.T) {
	v := compileShipped(t)
	ctx := cuecontext.New()
	u := v.LookupPath(cue.ParsePath("#DeployStorage")).Unify(ctx.CompileString(`{name: "data", class_hint: "fast"}`))
	if u.Err() == nil {
		if err := u.Validate(cue.Concrete(false)); err == nil {
			t.Fatal("#DeployStorage accepted class_hint: the field is not in the shape")
		}
	}
}
