package spec

import (
	"encoding/json"
	"testing"
)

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

// TestFieldDefaults_DEF3 pins the schema's own step of the defaults chain (D-DEF-3): the generated
// table carries #NodeDefault.mount's default `{default: {}}`, so every declared mount point is
// mounted (D-VOL-2), and every row is a JSON value the linker can merge.
func TestFieldDefaults_DEF3(t *testing.T) {
	got, ok := FieldDefaults["mount"]
	if !ok {
		t.Fatalf("FieldDefaults has no mount row; got %v", FieldDefaults)
	}
	var mount map[string]any
	if err := json.Unmarshal([]byte(got), &mount); err != nil {
		t.Fatalf("FieldDefaults[mount] = %q is not a JSON object: %v", got, err)
	}
	entry, ok := mount["default"].(map[string]any)
	if !ok || len(entry) != 0 {
		t.Fatalf("FieldDefaults[mount] = %q, want the entry default {default: {}}", got)
	}
	for field, value := range FieldDefaults {
		if !json.Valid([]byte(value)) {
			t.Errorf("FieldDefaults[%q] = %q is not JSON", field, value)
		}
	}
}
