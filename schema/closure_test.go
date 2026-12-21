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

// TestClosureReportShape holds the `closure` host method's reply to DESIGN.cue's #ClosureOutput
// (D-PLUG-6): it validates a reply against the CUE definition, decodes it into the generated Go
// type, and refuses the shapes DESIGN does not write. It does not compile on a tree without
// schema/closure.cue, because spec.ClosureOutput is generated from it.
func TestClosureReportShape(t *testing.T) {
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	def := ctx.CompileString(source).LookupPath(cue.ParsePath("#ClosureOutput"))

	const valid = `{plugin: [
		{word: "vm", repo: "opencharly/plugin-vm", rev: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", tag: ["v2026.276.1100", "main"], via: [[]], provide: ["subcommand:vm"], used: true, run: "binary"},
		{word: "build", repo: "opencharly/plugin-build", via: [["vm"]], provide: [], used: false, run: "in_process", override: "/work/plugin-build"},
	]}`
	v := def.Unify(ctx.CompileString(valid))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("the report DESIGN writes was refused: %v", err)
	}
	var got spec.ClosureOutput
	if err := v.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Plugin) != 2 || got.Plugin[0].Word != "vm" || got.Plugin[0].Run != "binary" || got.Plugin[1].Override != "/work/plugin-build" || got.Plugin[1].Via[0][0] != "vm" {
		t.Fatalf("decoded report loses a field: %+v", got)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var back spec.ClosureOutput
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the Go type does not round-trip its own JSON %s: %v", raw, err)
	}

	for name, invalid := range map[string]string{
		"no plugin list":                  `{}`,
		"a run word DESIGN lacks":         `{plugin: [{word: "vm", repo: "opencharly/plugin-vm", via: [], provide: [], used: true, run: "wasm"}]}`,
		"a release that is no CalVer tag": `{plugin: [{word: "vm", repo: "opencharly/plugin-vm", release: "main", via: [], provide: [], used: true, run: "binary"}]}`,
		"no word":                         `{plugin: [{repo: "opencharly/plugin-vm", via: [], provide: [], used: true, run: "binary"}]}`,
		"a key without its role":          `{plugin: [{word: "vm", repo: "opencharly/plugin-vm", via: [], provide: ["vm"], used: true, run: "binary"}]}`,
		"an undeclared field":             `{plugin: [{word: "vm", repo: "opencharly/plugin-vm", via: [], provide: [], used: true, run: "binary", digest: "sha256:0"}]}`,
	} {
		if err := def.Unify(ctx.CompileString(invalid)).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s: the schema accepted %s", name, invalid)
		}
	}
}
