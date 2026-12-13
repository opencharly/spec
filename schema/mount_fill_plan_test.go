package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// A fill plan names at least one mount, and each mount its volume, guest path and rows: a plan that
// would run nothing is not written, so it is not a valid one.
func TestMountFillPlanShape(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	def := ctx.CompileString(src).LookupPath(cue.ParsePath("#MountFillPlan"))
	if !def.Exists() {
		t.Fatal("#MountFillPlan is not defined in the shipped schema")
	}
	check := func(doc string) error {
		return def.Unify(ctx.CompileString(doc)).Validate(cue.Concrete(true))
	}
	row := `{command: "fetch", guard: {creates: "/data/done"}, after: ["api"]}`
	if err := check(`{mounts: [{volume: "app--data", path: "/data", pull: [` + row + `]}]}`); err != nil {
		t.Errorf("a plan with one command row was rejected: %v", err)
	}
	for name, doc := range map[string]string{
		"no mount":       `{mounts: []}`,
		"no row":         `{mounts: [{volume: "app--data", path: "/data", pull: []}]}`,
		"no volume":      `{mounts: [{path: "/data", pull: [` + row + `]}]}`,
		"no guest path":  `{mounts: [{volume: "app--data", pull: [` + row + `]}]}`,
		"an unknown key": `{mounts: [{volume: "app--data", path: "/data", host: "/x", pull: [` + row + `]}]}`,
	} {
		if err := check(doc); err == nil {
			t.Errorf("%s: %s was accepted", name, doc)
		}
	}
}
