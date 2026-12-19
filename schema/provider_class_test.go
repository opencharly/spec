package schema_test

// provider_class_test.go — the closed provider-class vocabulary is the role table's plugin roles.

import (
	"slices"
	"testing"

	"cuelang.org/go/cue"
)

// TestProviderClassNamesAreDesignsPluginRoles pins that #ProviderClassNames is DESIGN §4.2's role
// table without core's own row: kind, driver, verb, subcommand, type and api. `host` is core's own
// row, so no plugin manifest names it, and no class outside the table is accepted.
func TestProviderClassNamesAreDesignsPluginRoles(t *testing.T) {
	var got []string
	if err := compileShipped(t).LookupPath(cue.ParsePath("#ProviderClassNames")).Decode(&got); err != nil {
		t.Fatalf("decoding #ProviderClassNames: %v", err)
	}
	slices.Sort(got)
	want := []string{"api", "driver", "kind", "subcommand", "type", "verb"}
	if !slices.Equal(got, want) {
		t.Errorf("#ProviderClassNames = %v, want DESIGN's plugin roles %v", got, want)
	}
}
