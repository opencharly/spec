package schema_test

import (
	"encoding/json"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

// TestSecretDriverShapes holds the secret subsystem's `read` and `write` shapes to DESIGN.cue's
// #SecretKey, #SecretValue and #SecretWrite (D-DRV-1): each accepts the value DESIGN writes,
// decodes into its generated Go type and round-trips its JSON, and refuses the shapes DESIGN does
// not write. It does not compile on a tree without schema/secret.cue, because the Go types are
// generated from it.
func TestSecretDriverShapes(t *testing.T) {
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	root := ctx.CompileString(source)
	accept := func(def, value string, into any) {
		t.Helper()
		v := root.LookupPath(cue.ParsePath(def)).Unify(ctx.CompileString(value))
		if err := v.Validate(cue.Concrete(true)); err != nil {
			t.Fatalf("%s refused %s: %v", def, value, err)
		}
		if err := v.Decode(into); err != nil {
			t.Fatalf("%s does not decode into its Go type: %v", def, err)
		}
		raw, err := json.Marshal(into)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, into); err != nil {
			t.Fatalf("%s's Go type does not round-trip its own JSON %s: %v", def, raw, err)
		}
	}

	var key spec.SecretKey
	accept("#SecretKey", `{name: "github-token"}`, &key)
	var value spec.SecretValue
	accept("#SecretValue", `{value: "c2VjcmV0"}`, &value)
	var write spec.SecretWrite
	accept("#SecretWrite", `{name: "github-token", value: "c2VjcmV0"}`, &write)
	if key.Name != "github-token" || value.Value != "c2VjcmV0" || write.Name != "github-token" || write.Value != "c2VjcmV0" {
		t.Fatalf("a decoded shape loses a field: %+v %+v %+v", key, value, write)
	}

	for name, c := range map[string]struct{ def, value string }{
		"a key with no name":           {"#SecretKey", `{}`},
		"a name that is no #Name":      {"#SecretKey", `{name: "GitHub Token"}`},
		"a value that is no base64":    {"#SecretValue", `{value: "not base64!"}`},
		"a write with no value":        {"#SecretWrite", `{name: "github-token"}`},
		"an undeclared field on write": {"#SecretWrite", `{name: "github-token", value: "c2VjcmV0", lease: "shared"}`},
	} {
		if err := root.LookupPath(cue.ParsePath(c.def)).Unify(ctx.CompileString(c.value)).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s: %s accepted %s", name, c.def, c.value)
		}
	}
}
