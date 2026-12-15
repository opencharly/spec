package schema_test

import (
	"encoding/json"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/spec"
)

// TestTheHarnessNodeIsDesigns pins DESIGN.cue's #Harness through the contract's behaviour: what a
// harness node may say, what it may not, and the two words it takes when it says nothing.
func TestTheHarnessNodeIsDesigns(t *testing.T) {
	v := compileShipped(t)
	def := v.LookupPath(cue.ParsePath("#Harness"))
	if !def.Exists() {
		t.Fatal("#Harness does not resolve in the shipped schema")
	}
	node := func(src string) cue.Value {
		return def.Unify(cuecontext.New().CompileString(src))
	}
	const minimal = `description: "Reviews a change.", argv: ["claude", "-p"]`

	for _, c := range []struct {
		name, src string
		ok        bool
	}{
		{"the minimal node", minimal, true},
		{"every knob", minimal + `, model: "m", tool: ["Read"], permission: "bounded", prompt_via: "file",
			need: env: ANTHROPIC_API_KEY: {}, progress: {interval: "5m", no_improvement: "30m"}`, true},
		{"no argv", `description: "x"`, false},
		{"no description", `argv: ["claude"]`, false},
		{"the retired command field", minimal + `, command: ["claude"]`, false},
		{"the retired credential field", minimal + `, credential: [{src: "a", dst: "b"}]`, false},
		{"a permission word that is not one", minimal + `, permission: "root"`, false},
		{"a prompt_via word that is not one", minimal + `, prompt_via: "stdin"`, false},
		{"an unknown progress knob", minimal + `, progress: {every: "5m"}`, false},
	} {
		err := node("{" + c.src + "}").Validate(cue.Concrete(true))
		if (err == nil) != c.ok {
			t.Errorf("%s: accepted=%v, want %v (%v)", c.name, err == nil, c.ok, err)
		}
	}

	for field, want := range map[string]string{"permission": "standard", "prompt_via": "argv"} {
		got, _ := node("{" + minimal + "}").LookupPath(cue.ParsePath(field)).Default()
		if s, err := got.String(); err != nil || s != want {
			t.Errorf("%s defaults to %q (%v), want %q", field, s, err, want)
		}
	}
}

// TestTheHarnessGoNodeWritesDesignsKeys builds the generated type by its Go field names and judges
// what it encodes: a renamed or dropped `@go` annotation stops this compiling, and a wrong wire key
// is refused by the closed definition.
func TestTheHarnessGoNodeWritesDesignsKeys(t *testing.T) {
	v := compileShipped(t)
	node := spec.Harness{
		Description:    "Reviews a change.",
		Argv:           []spec.Text{"claude"},
		Permission:     "standard",
		PromptVia:      "file",
		VersionCommand: []spec.Text{"claude", "--version"},
		WorkingDir:     "/srv/work",
		OutputFormat:   "stream-json",
		Progress:       spec.HarnessProgress{Interval: "5m", NoImprovement: "30m"},
	}
	data, err := json.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	got := v.LookupPath(cue.ParsePath("#Harness")).Unify(cuecontext.New().CompileBytes(data))
	if err := got.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("the encoded node is refused: %v\n%s", err, data)
	}
}
