package spec

import (
	"reflect"
	"testing"
)

// The build tunables left a repository's `defaults:` block for the local document's
// `section: {build: …}` (DESIGN D-STORE-15), under DESIGN's names: `concurrency` (boxes at once)
// and `action_concurrency` (the IR actions of one build at once). The build WIRE envelopes carry
// the same knobs across the plugin boundary, so the renamed fields must be PRESENT on each of them,
// and on the section itself. The caller-side BuildRequest conveys intent, not tunables.
//
// The ABSENCE of the old names is asserted by the contract's list-driven guard
// (`retired.Identifiers`), which holds the withdrawn names in one place.
func TestBuildTunablesRenamedAcrossTheContract(t *testing.T) {
	for _, c := range []struct {
		typ    reflect.Type
		fields []string
	}{
		{reflect.TypeOf(BuildSection{}), []string{"Concurrency", "ActionConcurrency", "ActionConcurrencyLimit", "ContextIgnore", "Cache", "Daemon"}},
		{reflect.TypeOf(OperationsSection{}), []string{"Retention"}},
		{reflect.TypeOf(BuildResolveRequest{}), []string{"Concurrency", "ActionConcurrency"}},
		{reflect.TypeOf(BuildResolveReply{}), []string{"Concurrency", "ActionConcurrency", "Retention", "Daemon"}},
		{reflect.TypeOf(RetentionRequest{}), []string{"Retention"}},
	} {
		for _, field := range c.fields {
			if _, ok := c.typ.FieldByName(field); !ok {
				t.Errorf("%s must carry the field %q", c.typ, field)
			}
		}
	}
	for _, field := range []string{"Concurrency", "ActionConcurrency"} {
		if _, ok := reflect.TypeOf(BuildRequest{}).FieldByName(field); ok {
			t.Errorf("BuildRequest must not carry %q", field)
		}
	}
	// A box no longer carries a machine tunable: they are the section's (D-STORE-15).
	for _, gone := range []string{"Jobs", "ContextIgnore", "Cache", "Buildkit"} {
		if _, ok := reflect.TypeOf(Box{}).FieldByName(gone); ok {
			t.Errorf("Box must not carry %q: it is the local document's build section now", gone)
		}
	}
}
