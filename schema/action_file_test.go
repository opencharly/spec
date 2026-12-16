package schema_test

import (
	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"encoding/json"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
	"testing"
)

func TestSignedActionFileProjection(t *testing.T) {
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	def := ctx.CompileString(source).LookupPath(cue.ParsePath("#ActionFile"))
	v := def.Unify(ctx.CompileString(`{path:"/opt/fixture",content:"inert"}`))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		t.Fatal(err)
	}
	var typed spec.ActionFile
	if err := v.Decode(&typed); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(typed)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	t.Logf("file_projection=%s", raw)
	if out["path"] != "/opt/fixture" || out["content"] != "inert" {
		t.Fatalf("projected wire loses required source or path: %s", raw)
	}
	for _, invalid := range []string{`{content:"inert"}`, `{path:"relative",content:"inert"}`, `{path:"/opt/fixture",content:"a",dir:true}`, `{path:"/opt/fixture",arbitrary:"value"}`} {
		if err := def.Unify(ctx.CompileString(invalid)).Validate(cue.Concrete(true)); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
}
