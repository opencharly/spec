package schema_test

import (
	"reflect"
	"testing"

	"cuelang.org/go/cue"

	"github.com/opencharly/spec/internal/schematest"
	"github.com/opencharly/spec/spec"
)

// spec.Drivers is the driver table: every row of `_driver`, with every field as the table states it.
func TestTheGeneratedDriversAreTheDriverTable(t *testing.T) {
	v := schematest.Compile(t).LookupPath(cue.MakePath(cue.Hid("_driver", "_")))
	it, err := v.Fields()
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for it.Next() {
		word := it.Selector().Unquoted()
		seen++
		var want spec.DriverRow
		if err := it.Value().Decode(&want); err != nil {
			t.Fatalf("%s: %v", word, err)
		}
		got, ok := spec.Drivers[word]
		if !ok {
			t.Errorf("spec.Drivers has no row %s", word)
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: spec.Drivers has %+v, the table %+v", word, got, want)
		}
	}
	if seen == 0 || seen != len(spec.Drivers) {
		t.Errorf("the table has %d rows, spec.Drivers %d", seen, len(spec.Drivers))
	}
}
