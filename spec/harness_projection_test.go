package spec_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

func TestSignedHarnessTemplate(t *testing.T) {
	raw := json.RawMessage(`{"description":"fixture","argv":["example-harness","${PROMPT}"],"permission":"standard","progress":{"interval":"5m","no_improvement":"30m"},"version_command":["example-harness","version"]}`)
	child := &spec.UnifiedFile{PluginKinds: map[string]map[string]json.RawMessage{"harness": {"review": raw}}}
	root := &spec.UnifiedFile{
		PluginKinds: map[string]map[string]json.RawMessage{
			"agent":   {"retired": json.RawMessage(`{"command":["old"]}`)},
			"harness": {"coder": raw},
		},
		Namespaces: map[string]*spec.UnifiedFile{"tooling": child, "shared": child},
	}
	projected := root.ProjectTemplates()
	if projected == nil {
		t.Fatal("harness-only project lost its template projection")
	}
	catalog := projected.ByKind("harness")
	if len(projected.Harness) != 3 || len(catalog) != 3 {
		t.Fatalf("want exactly three harness names, got %d from projection and %d from lookup", len(projected.Harness), len(catalog))
	}
	for _, name := range []string{"coder", "tooling.review", "shared.review"} {
		if !bytes.Equal(projected.Harness[name], raw) || !bytes.Equal(catalog[name], raw) {
			t.Fatalf("lost raw harness body for %q", name)
		}
	}
	if catalog["retired"] != nil || projected.ByKind("agent") != nil {
		t.Fatal("legacy agent body leaked into the harness catalog")
	}
	schemaSource, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := cuecontext.New()
	h := c.CompileString(schemaSource).LookupPath(cue.ParsePath("#Harness"))
	if err := h.Unify(c.CompileBytes(raw)).Validate(cue.Concrete(true)); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(catalog["tooling.review"]))
	decoder.DisallowUnknownFields()
	var got spec.Harness
	if err := decoder.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Argv) != 2 || got.Argv[1] != "${PROMPT}" || got.Permission != "standard" || got.Progress.Interval != "5m" || got.Progress.NoImprovement != "30m" {
		t.Fatalf("incorrect typed fields: %+v", got)
	}
	for _, bad := range []string{`{"description":"fixture","argv":["example-harness"],"command":["old"]}`, `{"description":"fixture","argv":["example-harness"],"permission":"root"}`, `{"description":"fixture","argv":["example-harness"],"credential":[]}`} {
		if err := h.Unify(c.CompileString(bad)).Validate(cue.Concrete(true)); err == nil {
			t.Fatalf("accepted legacy/invalid input: %s", bad)
		}
	}
}
