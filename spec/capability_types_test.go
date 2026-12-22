package spec

import (
	"slices"
	"testing"

	"cuelang.org/go/cue"

	"github.com/opencharly/spec/internal/schematest"
)

// TestCapabilityTypesAreTheKeysOfNeedUseProvide: a type word the loader records for a `need:`,
// `use:` or `provide:` key is judged against CapabilityTypes (D-VAL-16), so the list and the keys
// those three maps accept are one set.
func TestCapabilityTypesAreTheKeysOfNeedUseProvide(t *testing.T) {
	keys := map[string]bool{}
	composed := schematest.Compile(t)
	for _, def := range []string{"#Need", "#Use", "#Provide"} {
		fields, err := composed.LookupPath(cue.ParsePath(def)).Fields(cue.Optional(true))
		if err != nil {
			t.Fatalf("%s: %v", def, err)
		}
		for fields.Next() {
			keys[fields.Selector().Unquoted()] = true
		}
	}
	for key := range keys {
		if !slices.Contains(CapabilityTypes, key) {
			t.Errorf("%q is a need, use or provide key and no capability type", key)
		}
	}
	for _, word := range CapabilityTypes {
		if !keys[word] {
			t.Errorf("capability type %q is no need, use or provide key", word)
		}
	}
}
