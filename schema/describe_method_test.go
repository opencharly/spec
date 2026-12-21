package schema_test

import (
	"encoding/json"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

// TestDescribeOutputShape holds the `describe` reply to DESIGN.cue's #DescribeOutput (D-PROTO-5):
// it validates a reply naming the module and the methods per key, decodes it into the generated Go
// type, and refuses what DESIGN does not write — a release or a digest, a role that is not a
// plugin role, a duplicated method, a key word with a capital. It does not compile on a tree
// without schema/describe_method.cue, because spec.DescribeOutput is generated from it.
func TestDescribeOutputShape(t *testing.T) {
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	def := ctx.CompileString(source).LookupPath(cue.ParsePath("#DescribeOutput"))
	const module = `module: "github.com/opencharly/plugin-example"`
	const method = `, method: {kind: {example: ["validate", "resolve"]}, verb: {probe: ["check"]}}`
	v := def.Unify(ctx.CompileString("{" + module + method + "}"))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("the reply DESIGN writes was refused: %v", err)
	}
	var got spec.DescribeOutput
	if err := v.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Module != "github.com/opencharly/plugin-example" || len(got.Method.Kind["example"]) != 2 || got.Method.Verb["probe"][0] != "check" {
		t.Fatalf("decoded reply loses a field: %+v", got)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var back spec.DescribeOutput
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the Go type does not round-trip its own JSON %s: %v", raw, err)
	}

	for name, body := range map[string]string{
		"a reply without a module":  `{method: {kind: {example: ["validate"]}}}`,
		"a reply without methods":   `{` + module + `}`,
		"a reply with a release":    `{` + module + method + `, release: "v2026.354.1318"}`,
		"a reply with a digest":     `{` + module + method + `, source_digest: "sha256:` + strings.Repeat("a", 64) + `"}`,
		"a method of the host role": `{` + module + `, method: {host: {example: ["get"]}}}`,
		"a method listed twice":     `{` + module + `, method: {kind: {example: ["validate", "validate"]}}}`,
		"a key word with a capital": `{` + module + `, method: {kind: {Example: ["validate"]}}}`,
	} {
		if err := def.Unify(ctx.CompileString(body)).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s: the schema accepted %s", name, body)
		}
	}
}
