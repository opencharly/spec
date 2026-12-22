package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/internal/schematest"
)

// TestAWordScalarTakesTheWordsOfItsTable holds each definition through which another module uses a word
// table (D-SCH-11) to the rows DESIGN.cue has for that table, and to no word of another table.
func TestAWordScalarTakesTheWordsOfItsTable(t *testing.T) {
	design, contract, ctx := []byte(designCue(t)), schematest.Compile(t), cuecontext.New()
	tables := map[string]map[string]bool{}
	for definition, table := range map[string]string{"#ScopeWord": "_scope", "#CaptureWord": "_capture", "#LeaseModeWord": "_leaseMode"} {
		tables[definition] = tableRows(t, "DESIGN.cue", design, table)
		if len(tables[definition]) == 0 {
			t.Fatalf("DESIGN.cue declares no %s rows, so the test would compare nothing", table)
		}
	}
	for definition, own := range tables {
		scalar := contract.LookupPath(cue.ParsePath(definition))
		if err := scalar.Err(); err != nil {
			t.Errorf("%s: %v", definition, err)
			continue
		}
		for _, words := range tables {
			for word := range words {
				if err := scalar.Unify(ctx.Encode(word)).Validate(cue.Concrete(true)); (err == nil) != own[word] {
					t.Errorf("%s %q: %v, want taken=%v", definition, word, err, own[word])
				}
			}
		}
	}
}
