package spec

import "testing"

// TestFieldCovers_DEF6 pins the generated cover table (S9, D-DEF-6): the two
// named-entry maps the schema marks, and the declaration each covers. The table is
// generated from the @covers attributes, so this test fails when a marking is
// dropped or one kind/name pair drifts.
func TestFieldCovers_DEF6(t *testing.T) {
	want := map[string]FieldCover{
		"publish": {Kind: CoverProvide, Name: "endpoint"},
		"mount":   {Kind: CoverDeclare, Name: "mount"},
	}
	for field, cover := range want {
		got, ok := FieldCovers[field]
		if !ok {
			t.Errorf("FieldCovers has no %q row; got %v", field, FieldCovers)
			continue
		}
		if got != cover {
			t.Errorf("FieldCovers[%q] = %+v, want %+v", field, got, cover)
		}
	}
	for field, cover := range FieldCovers {
		if cover.Kind != CoverProvide && cover.Kind != CoverDeclare {
			t.Errorf("FieldCovers[%q].Kind = %q, want one of the two @covers kinds", field, cover.Kind)
		}
		if cover.Name == "" {
			t.Errorf("FieldCovers[%q].Name is empty", field)
		}
	}
}
