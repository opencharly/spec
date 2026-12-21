package main

import (
	"path/filepath"
	"slices"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
)

// DESIGN §4's method table, word for word: one row per method, plus the two control methods
// (D-PROTO-1). A change to the table must change this list, and the service is rendered from
// the table, so this is the gate that keeps the wire and the design one shape.
func TestMethodTableIsDesigns(t *testing.T) {
	abs, _ := filepath.Abs("../../protocol/schema")
	inst := load.Instances([]string{"."}, &load.Config{Dir: abs})
	v := cuecontext.New().BuildInstance(inst[0])
	if err := v.Validate(); err != nil {
		t.Fatalf("protocol schema: %v", err)
	}
	table, _ := filepath.Abs("../../schema")
	rows := cuecontext.New().BuildInstance(load.Instances([]string{"."}, &load.Config{Dir: table})[0]).LookupPath(cue.ParsePath("methodTable"))
	words := []string{}
	for it, _ := rows.Fields(); it.Next(); {
		words = append(words, it.Selector().Unquoted())
	}
	slices.Sort(words)
	want := []string{"activate", "admit", "audit", "bind", "build", "call", "capture", "check",
		"closure", "commit", "exec", "get", "grant", "lease", "log", "migrate", "project", "put", "read", "realize", "report",
		"resolve", "restore", "run", "status", "step", "transition", "unbind", "validate", "venue", "write"}
	if !slices.Equal(words, want) {
		t.Fatalf("method table rows = %v, want DESIGN §4's %v", words, want)
	}
	for word, role := range map[string]string{"check": "verb", "exec": "host", "bind": "type", "run": "subcommand", "call": "api", "build": "kind", "realize": "driver", "read": "driver", "write": "driver"} {
		if got := rows.LookupPath(cue.ParsePath(word + ".role")); got.Err() != nil || gotKind(got) != role {
			t.Errorf("%s role = %v, want %q", word, got, role)
		}
	}
	streams := v.LookupPath(cue.ParsePath("#StreamMethodWord"))
	var got []string
	_ = streams.Decode(&got)
	slices.Sort(got)
	if wantStream := []string{"capture", "exec", "log", "realize", "restore", "run"}; !slices.Equal(got, wantStream) {
		t.Errorf("streaming methods = %v, want %v", got, wantStream)
	}
}

func gotKind(v cue.Value) string { s, _ := v.String(); return s }

// S11: every row is data its row schema types, so a row with a role no table declares, a field the
// schema does not have, or no output is refused.
func TestMethodRowSchemaRefusesABadRow(t *testing.T) {
	abs, _ := filepath.Abs("../../schema")
	ctx := cuecontext.New()
	v := ctx.BuildInstance(load.Instances([]string{"."}, &load.Config{Dir: abs})[0])
	row := v.LookupPath(cue.ParsePath("#MethodRow"))
	check := func(body string) error {
		return row.Unify(ctx.CompileString(body)).Validate(cue.Concrete(true))
	}
	const good = `{role: "verb", input: "#CheckInput", output: "#CheckOutput", msg: "Check"}`
	if err := check(good); err != nil {
		t.Fatalf("a row of the table's form was refused: %v", err)
	}
	for name, body := range map[string]string{
		"a role of no table":       `{role: "nothing", input: "#A", output: "#B", msg: "A"}`,
		"a field of no schema":     `{role: "verb", input: "#A", output: "#B", msg: "A", retries: 1}`,
		"no output":                `{role: "verb", input: "#A", msg: "A"}`,
		"no message name":          `{role: "verb", input: "#A", output: "#B"}`,
		"a stream that is no bool": `{role: "verb", input: "#A", output: "#B", msg: "A", stream: "yes"}`,
	} {
		if err := check(body); err == nil {
			t.Errorf("%s was accepted: %s", name, body)
		}
	}
}
