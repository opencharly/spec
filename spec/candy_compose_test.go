package spec

import "testing"

// TestCompositionIsRequireOnly pins D-CANDY-2's one composition field as DESIGN names it: a candy
// composes with `require:`, and the retired `candy:` list is refused. The same field serves a box,
// which is a candy with `from:` (§14.1).
func TestCompositionIsRequireOnly(t *testing.T) {
	schema := loadVmSchema(t)
	for _, def := range []string{"#Candy", "#Box"} {
		if err := validateDef(t, schema, def, `{description: "x", require: ["a"]}`); err != nil {
			t.Errorf("%s: require: refused with %v, want acceptance", def, err)
		}
		if err := validateDef(t, schema, def, `{description: "x", candy: ["a"]}`); err == nil {
			t.Errorf("%s: the retired candy: list was accepted", def)
		}
	}
}
