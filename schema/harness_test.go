package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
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
		{"the retired command field", `description: "x", command: ["claude"]`, false},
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
