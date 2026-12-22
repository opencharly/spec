package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// TestReferenceLists: a `require:` list takes node references and repository references of the one
// written form; a node list takes no repository reference; neither names an item twice (D-REF-3,
// D-VAL-2, D-VAL-24).
func TestReferenceLists(t *testing.T) {
	root := compiled(t, "")
	if err := root.Err(); err != nil {
		t.Fatal(err)
	}
	const repository = `"@github.com/opencharly/layer-x:v2026.001.0000"`
	for _, c := range []struct {
		def, body string
		ok        bool
	}{
		{"#RefSet", `["a", "ns.b", ` + repository + `]`, true},
		{"#RefSet", `["a", "a"]`, false},
		{"#RefSet", `["@github.com/opencharly/layer-x"]`, false},
		{"#RefSet", `["@github.com/opencharly/layer-x/candy/y:v2026.001.0000"]`, false},
		{"#RefSet", `["Bad_Name"]`, false},
		{"#RefList", `["a", "ns.b"]`, true},
		{"#RefList", `[` + repository + `]`, false},
		{"#RefList", `["a", "a"]`, false},
	} {
		err := root.LookupPath(cue.ParsePath(c.def)).Unify(cuecontext.New().CompileString(c.body)).Validate(cue.Concrete(true))
		if (err == nil) != c.ok {
			t.Errorf("%s %s: accepted=%v, want %v: %v", c.def, c.body, err == nil, c.ok, err)
		}
	}
}
