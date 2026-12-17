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

// #CheckInput is the shape the method table names as the verb check row's input (D-VERB-9: config,
// venue, the optional run_as, and the resolved check context phase, os, dial_timeout and
// endpoint), and its Go type is the one a fetched verb plugin decodes. The table states the name
// as a string, so nothing unifies it: without this guard the row can name a shape no module
// declares.
func TestCheckInputIsDeclaredAndGenerated(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	v := cuecontext.New().CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	def := v.LookupPath(cue.ParsePath("#CheckInput"))
	if !def.Exists() {
		t.Fatal("#CheckInput is not declared in the shipped schema, though the method table names " +
			"it as the verb check row's input; a fetched verb plugin has nothing to decode")
	}
	var fields []string
	it, _ := def.Fields(cue.Optional(true))
	for it.Next() {
		fields = append(fields, it.Selector().Unquoted())
	}
	for _, want := range []string{"config", "venue", "run_as", "phase", "os", "dial_timeout", "endpoint"} {
		found := false
		for _, f := range fields {
			if f == want {
				found = true
			}
		}
		if !found {
			t.Errorf("#CheckInput has no %q field (D-VERB-9 gives it config, venue, run_as, phase, os, dial_timeout and endpoint); it lists %v", want, fields)
		}
	}
	// The generated projection is the type a fetched verb plugin decodes; config, venue and phase are required.
	in := spec.CheckInput{Config: spec.Opaque{}, Venue: spec.VenueOutput{}, Phase: "deployment"}
	if in.Config == nil {
		t.Fatal("spec.CheckInput is not constructible — the generated type is missing")
	}
	if err := v.LookupPath(cue.ParsePath("#CheckInput")).Unify(cuecontext.New().CompileString(`{config: {}, venue: {shell: {}, access: ["exec"]}}`)).Validate(cue.Concrete(true)); err == nil {
		t.Fatal("#CheckInput accepted a value without its required phase")
	}
	if err := v.LookupPath(cue.ParsePath("#CheckInput")).Unify(cuecontext.New().CompileString(`{config: {}}`)).Validate(cue.Concrete(true)); err == nil {
		t.Fatal("#CheckInput accepted a value without its required venue")
	}
}
