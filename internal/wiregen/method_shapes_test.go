package main

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

// #ResolveOutput is the shape the method table names as the kind resolve row's output, and its
// Go type is the one a plugin marshals. The table states the name as a string, so nothing unifies
// it: without this guard a row can name a shape no module declares, and only a plugin answering
// the row meets the gap.
func TestResolveOutputIsDeclaredAndGenerated(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	v := cuecontext.New().CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}

	def := v.LookupPath(cue.ParsePath("#ResolveOutput"))
	if !def.Exists() {
		t.Fatal("#ResolveOutput is not declared in the shipped schema, though the method table names " +
			"it as the kind resolve row's output; a plugin answering that row has nothing to marshal")
	}
	// A definition's required fields are listed by Fields(); each one's value is the
	// incompleteness `required but not present` until a body supplies it.
	var fields []string
	it, _ := def.Fields()
	for it.Next() {
		fields = append(fields, it.Selector().Unquoted())
	}
	for _, want := range []string{"value", "digest"} {
		found := false
		for _, f := range fields {
			if f == want {
				found = true
			}
		}
		if !found {
			t.Errorf("#ResolveOutput has no %q field (DESIGN.cue:1443 gives it value and digest); it lists %v", want, fields)
		}
	}

	// The generated projection is the type a plugin marshals instead of declaring its own copy.
	out := spec.ResolveOutput{Digest: spec.Digest("sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")}
	if out.Digest == "" {
		t.Fatal("spec.ResolveOutput.Digest is not settable — the generated reply type is missing")
	}
}
