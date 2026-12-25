package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// TestReferenceLists: a list of references names nodes, by a short or a namespaced name, each once,
// and takes no repository reference (D-REF-1).
func TestReferenceLists(t *testing.T) {
	root := compileShipped(t)
	const repository = `"@github.com/opencharly/layer-x:v2026.001.0000"`
	for _, c := range []struct {
		def, body string
		ok        bool
	}{
		{"#RefSet", `["a", "ns.b"]`, true},
		{"#RefSet", `[]`, true},
		{"#RefSet", `["a", "a"]`, false},
		{"#RefSet", `["Bad_Name"]`, false},
		{"#RefSet", `["a", ` + repository + `]`, false},
		{"#RefSet", `["@github.com/opencharly/layer-x"]`, false},
		{"#RefSet", `["@github.com/opencharly/layer-x/candy/y:v2026.001.0000"]`, false},
	} {
		err := root.LookupPath(cue.ParsePath(c.def)).Unify(cuecontext.New().CompileString(c.body)).Validate(cue.Concrete(true))
		if (err == nil) != c.ok {
			t.Errorf("%s %s: accepted=%v, want %v: %v", c.def, c.body, err == nil, c.ok, err)
		}
	}
}
