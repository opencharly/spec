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

const (
	describeDigestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	describeDigestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	describeDigestC = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
)

// TestDescribeOutputShape holds the `describe` reply to DESIGN.cue's #DescribeOutput (§4.4,
// D-PROTO-5): it validates the reply DESIGN writes, with and without a release (a repository
// override has none, D-REF-9), decodes it into the generated Go type, and refuses what DESIGN does
// not write — a missing digest, an unknown field of the retired reply, a role that is not a plugin
// role, a duplicated method. It does not compile on a tree without schema/describe_method.cue,
// because spec.DescribeOutput is generated from it.
func TestDescribeOutputShape(t *testing.T) {
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	def := ctx.CompileString(source).LookupPath(cue.ParsePath("#DescribeOutput"))
	digests := `source_digest: "` + describeDigestA + `", schema_digest: "` + describeDigestB + `", manifest_digest: "` + describeDigestC + `"`

	const released = `module: "github.com/opencharly/plugin-example", release: "v2026.354.1318", `
	const method = `, method: {kind: {example: ["validate", "resolve"]}, verb: {probe: ["check"]}}`
	v := def.Unify(ctx.CompileString("{" + released + digests + method + "}"))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("the reply DESIGN writes was refused: %v", err)
	}
	var got spec.DescribeOutput
	if err := v.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Module != "github.com/opencharly/plugin-example" || got.Release != "v2026.354.1318" ||
		string(got.SourceDigest) != describeDigestA || string(got.SchemaDigest) != describeDigestB ||
		string(got.ManifestDigest) != describeDigestC || len(got.Method.Kind["example"]) != 2 || got.Method.Verb["probe"][0] != "check" {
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

	override := def.Unify(ctx.CompileString(`{module: "github.com/opencharly/plugin-example", ` + digests + method + `}`))
	if err := override.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("a reply with no release (a repository override) was refused: %v", err)
	}

	for name, body := range map[string]string{
		"a reply without a module":         `{` + digests + method + `}`,
		"a reply without a source digest":  `{module: "github.com/opencharly/plugin-example", schema_digest: "` + describeDigestB + `", manifest_digest: "` + describeDigestC + `"` + method + `}`,
		"a reply without methods":          `{module: "github.com/opencharly/plugin-example", ` + digests + `}`,
		"a reply with a retired field":     `{module: "github.com/opencharly/plugin-example", ` + digests + method + `, calver: "v2026.354.1318"}`,
		"a reply with a digest of no hash": `{module: "github.com/opencharly/plugin-example", source_digest: "abc", schema_digest: "` + describeDigestB + `", manifest_digest: "` + describeDigestC + `"` + method + `}`,
		"a method of the host role":        `{module: "github.com/opencharly/plugin-example", ` + digests + `, method: {host: {example: ["get"]}}}`,
		"a method listed twice":            `{module: "github.com/opencharly/plugin-example", ` + digests + `, method: {kind: {example: ["validate", "validate"]}}}`,
		"a key word with a capital":        `{module: "github.com/opencharly/plugin-example", ` + digests + `, method: {kind: {Example: ["validate"]}}}`,
	} {
		if err := def.Unify(ctx.CompileString(body)).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s: the schema accepted %s", name, body)
		}
	}
}
