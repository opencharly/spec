package spec

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestCapabilityTypesAreTheKeysOfNeedUseProvide: a type word the loader records for a `need:`,
// `use:` or `provide:` key is judged against CapabilityTypes (D-VAL-16), so the list and the keys
// those three maps accept are one set.
func TestCapabilityTypesAreTheKeysOfNeedUseProvide(t *testing.T) {
	keys := map[string]bool{}
	for _, v := range []any{Need{}, Use{}, Provide{}} {
		typ := reflect.TypeOf(v)
		for i := range typ.NumField() {
			key, _, _ := strings.Cut(typ.Field(i).Tag.Get("yaml"), ",")
			keys[key] = true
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
