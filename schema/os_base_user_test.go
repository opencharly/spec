package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// TestTheOsBaseUserIsAName holds DESIGN.cue's `base_user?: #Name`: the account an image of this os
// adopts is a name, and the uid, gid and home are image facts. The struct form is refused, so a
// consumer cannot author them.
func TestTheOsBaseUserIsAName(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concat schema: %v", err)
	}
	ctx := cuecontext.New()
	osDef := ctx.CompileString(src).LookupPath(cue.ParsePath("#Os"))
	if osDef.Err() != nil {
		t.Fatalf("#Os: %v", osDef.Err())
	}
	check := func(t *testing.T, body string, wantValid bool) {
		t.Helper()
		err := osDef.Unify(ctx.CompileString(body)).Validate(cue.Concrete(true))
		if wantValid && err != nil {
			t.Errorf("%s: %v", body, err)
		}
		if !wantValid && err == nil {
			t.Errorf("%s was accepted", body)
		}
	}
	base := `{description: "Fedora", family: "fedora", package_manager: "dnf", init: {system: "systemd", container: "systemd"}`
	check(t, base+`, base_user: "user"}`, true)
	check(t, base+`, base_user: {name: "user"}}`, false)
	check(t, base+`, base_user: {name: "user", uid: 1000}}`, false)
}
