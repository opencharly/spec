package spec

import (
	"reflect"
	"strings"
	"testing"
)

// TestTheResolvedBoxViewHoldsEveryResolvedBoxField pins #ResolvedBoxView's contract: it carries
// every serialized field of ResolvedBox, so a projection into it drops nothing.
func TestTheResolvedBoxViewHoldsEveryResolvedBoxField(t *testing.T) {
	names := func(v any) map[string]bool {
		out := map[string]bool{}
		for _, f := range reflect.VisibleFields(reflect.TypeOf(v)) {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if f.IsExported() && name != "-" {
				// The two types spell a few fields differently (snake_case, camelCase).
				if name == "" {
					name = f.Name
				}
				out[strings.ToLower(strings.ReplaceAll(name, "_", ""))] = true
			}
		}
		return out
	}
	view := names(ResolvedBoxView{})
	for field := range names(ResolvedBox{}) {
		if !view[field] {
			t.Errorf("ResolvedBox field %q is not on ResolvedBoxView", field)
		}
	}
}
