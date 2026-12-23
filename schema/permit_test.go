package schema_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/spec"
)

// permitOf decodes who may ask for each row of a table. A row that says nothing has the empty list.
func permitOf(t *testing.T, where, src, table string) map[string][]string {
	t.Helper()
	v := cuecontext.New().CompileString(src + "\n#TestPermit: {for k, r in " + table + " {(k): r.permit}}\n")
	if err := v.Err(); err != nil {
		t.Fatalf("%s: %v", where, err)
	}
	var out map[string][]string
	if err := v.LookupPath(cue.ParsePath("#TestPermit")).Decode(&out); err != nil {
		t.Fatalf("%s %s: %v", where, table, err)
	}
	if len(out) == 0 {
		t.Fatalf("%s: %s has no row, so there is nothing to compare", where, table)
	}
	return out
}

// D-ROLE-7: each row spec has permits what DESIGN.cue says, and the Go table says the same.
func TestEveryRowPermitsWhatDesignSays(t *testing.T) {
	design, local := designCue(t), concatSchema(t)
	for _, c := range []struct {
		design, local string
		generated     map[string][]string
	}{
		{"_method", "method", spec.MethodPermits},
		{"_store", "_store", spec.StorePermits},
	} {
		want, got := permitOf(t, "DESIGN.cue", design, c.design), permitOf(t, "schema", local, c.local)
		for row, words := range got {
			if designed, ok := want[row]; !ok || !slices.Equal(words, designed) {
				t.Errorf("%s.%s permits %v, and DESIGN.cue says %v", c.local, row, words, designed)
			}
		}
		maps.DeleteFunc(got, func(_ string, words []string) bool { return len(words) == 0 })
		if !maps.EqualFunc(got, c.generated, slices.Equal) {
			t.Errorf("the Go table of %s is %v, and the schema says %v", c.local, c.generated, got)
		}
	}
}

// D-ROLE-7: a candy lists under `host` exactly the rows that permit `served_command`.
func TestHostNamesTheRowsACommandMayAskFor(t *testing.T) {
	for _, table := range []map[string][]string{spec.MethodPermits, spec.StorePermits} {
		for row, words := range table {
			served := slices.Contains(words, "served_command")
			for _, def := range []string{"#Need", "#Use"} {
				if err := unifyConcrete(t, def, fmt.Sprintf(`{host: {%s: {}}}`, row)); (err == nil) != served {
					t.Errorf("%s of host.%s: %v, want accepted = %v", def, row, err, served)
				}
			}
		}
	}
	for name, doc := range map[string]string{
		"a method core alone calls":           `{host: {bind: {}}}`,
		"get, whose store has the permission": `{host: {get: {}}}`,
		"a word that is no row":               `{host: {nothing: {}}}`,
		"a row with a field it does not have": `{host: {step: {command: "x"}}}`,
	} {
		if err := unifyConcrete(t, "#Need", doc); err == nil {
			t.Errorf("#Need accepted %s: %s", name, doc)
		}
	}
	if err := unifyConcrete(t, "#Provide", `{host: {step: {}}}`); err == nil {
		t.Error("#Provide accepted host, whose rows core alone serves")
	}
}

// S11: a row names a permission of the table or none, and a store always names one.
func TestARowRefusesAPermissionOfNoTable(t *testing.T) {
	for doc, accepted := range map[string]bool{
		`{role: "host", input: {}, output: {}, permit: ["always"]}`:  true,
		`{role: "host", input: {}, output: {}}`:                      true,
		`{role: "host", input: {}, output: {}, permit: ["anybody"]}`: false,
	} {
		if err := unifyConcrete(t, "#MethodRow", doc); (err == nil) != accepted {
			t.Errorf("#MethodRow of %s: %v, want accepted = %v", doc, err, accepted)
		}
	}
	for doc, accepted := range map[string]bool{
		`{key: {}, value: {}, permit: ["always"]}`:  true,
		`{key: {}, value: {}}`:                      false,
		`{key: {}, value: {}, permit: ["anybody"]}`: false,
	} {
		if err := unifyConcrete(t, "#StoreRow", doc); (err == nil) != accepted {
			t.Errorf("#StoreRow of %s: %v, want accepted = %v", doc, err, accepted)
		}
	}
}
