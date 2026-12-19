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

func leaseDef(t *testing.T, name string) (cue.Value, *cue.Context) {
	t.Helper()
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	return ctx.CompileString(source).LookupPath(cue.ParsePath(name)), ctx
}

// TestLeaseInputShape holds the `lease` host method's request to DESIGN.cue's #LeaseInput
// (D-HW-4, D-HW-13, D-HW-14): the two keys DESIGN writes, `recover` with no argument and `end`
// holding the claimant, are accepted and decode into the generated Go type; every other shape is
// refused. It does not compile on a tree without schema/lease.cue, because spec.LeaseInput is
// generated from it.
func TestLeaseInputShape(t *testing.T) {
	def, ctx := leaseDef(t, "#LeaseInput")
	for name, valid := range map[string]string{
		"recover":    `{recover: {}}`,
		"end a name": `{end: {claimant: "check-web"}}`,
	} {
		v := def.Unify(ctx.CompileString(valid))
		if err := v.Validate(cue.Concrete(true)); err != nil {
			t.Fatalf("%s: the request DESIGN writes was refused: %v", name, err)
		}
		var got spec.LeaseInput
		if err := v.Decode(&got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var back spec.LeaseInput
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("%s: the Go type does not round-trip its own JSON %s: %v", name, raw, err)
		}
	}
	for name, invalid := range map[string]string{
		"no key":                     `{}`,
		"an unknown key":             `{freeze: {}}`,
		"the retired read key":       `{status: {}}`,
		"a claimant on recover":      `{recover: {claimant: "check-web"}}`,
		"an end without a claimant":  `{end: {}}`,
		"two keys":                   `{recover: {}, end: {claimant: "check-web"}}`,
		"a claimant that is no name": `{end: {claimant: "Check_Web"}}`,
	} {
		if err := def.Unify(ctx.CompileString(invalid)).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s: the schema accepted %s", name, invalid)
		}
	}
}

// TestLeaseOutputShape holds the method's answer to DESIGN.cue's #LeaseOutput: a record with its
// derived reason, a resumed holder and a left holder with its reason are accepted and decode into
// the generated Go types; a record without its state, a left holder without its reason and a
// record with a word DESIGN lacks are refused.
func TestLeaseOutputShape(t *testing.T) {
	def, ctx := leaseDef(t, "#LeaseOutput")
	const valid = `{
		lease: [{state: {claimant: "check-web", resource: "gpu0", mode: "exclusive",
			process: {id: 4242, started: "12345", boot: "boot-1"}, progress: "ending", outcome: "success",
			holder: ["pod.web"]}, stranded: "another claim holds gpu0"}],
		resumed: ["pod.api"],
		left: [{claimant: "check-web", holder: "pod.web", reason: "another claim holds gpu0"}],
	}`
	v := def.Unify(ctx.CompileString(valid))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("the answer DESIGN writes was refused: %v", err)
	}
	var got spec.LeaseOutput
	if err := v.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Lease) != 1 || got.Lease[0].State.Claimant != "check-web" || got.Lease[0].State.Progress != "ending" ||
		got.Lease[0].State.Process.Id != 4242 || got.Lease[0].Stranded != "another claim holds gpu0" ||
		len(got.Resumed) != 1 || len(got.Left) != 1 || got.Left[0].Holder != "pod.web" {
		t.Fatalf("decoded answer loses a field: %+v", got)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var back spec.LeaseOutput
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the Go type does not round-trip its own JSON %s: %v", raw, err)
	}
	// The three lists are written without `!` in DESIGN.cue, so an answer with nothing to report is
	// the empty value and is accepted, as it is for the other output shapes.
	if err := def.Unify(ctx.CompileString(`{}`)).Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("an answer with nothing to report was refused: %v", err)
	}
	for name, invalid := range map[string]string{
		"a record without its state":   `{lease: [{stranded: "x"}], resumed: [], left: []}`,
		"a left holder without why":    `{lease: [], resumed: [], left: [{claimant: "check-web", holder: "pod.web"}]}`,
		"a progress word DESIGN lacks": `{lease: [{state: {claimant: "check-web", resource: "gpu0", mode: "exclusive", process: {id: 1, started: "1", boot: "b"}, progress: "freezing", holder: []}}], resumed: [], left: []}`,
		"two resources in a record":    `{lease: [{state: {claimant: "check-web", resource: ["gpu0", "cpu0"], mode: "exclusive", process: {id: 1, started: "1", boot: "b"}, progress: "held", holder: []}}], resumed: [], left: []}`,
		"an outcome DESIGN lacks":      `{lease: [{state: {claimant: "check-web", resource: "gpu0", mode: "exclusive", process: {id: 1, started: "1", boot: "b"}, progress: "ending", outcome: "maybe", holder: []}}], resumed: [], left: []}`,
	} {
		if err := def.Unify(ctx.CompileString(invalid)).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s: the schema accepted %s", name, invalid)
		}
	}
}
