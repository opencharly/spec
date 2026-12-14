package spec

// resolved_need_test.go — the resolved model carries each node's declared need (D-HW-1,
// D-CAP-6): #ResolvedBox and #CandyView expose it as data, and the union across a stack is
// the caller's, computed where it is used (never a pre-computed aggregate).

import (
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestCandyViewCarriesNeed(t *testing.T) {
	schema := loadVmSchema(t)
	if err := validateDef(t, schema, "#CandyView", `{name: "x", need: {gpu: {amd: {memory: "8G"}}}}`); err != nil {
		t.Fatalf("#CandyView with a need: %v", err)
	}
}

func TestResolvedBoxCarriesNeed(t *testing.T) {
	var b ResolvedBox
	if err := yaml.Unmarshal([]byte("name: x\nneed:\n  device:\n    kvm: {}\n"), &b); err != nil {
		t.Fatalf("decode a resolved box's need: %v", err)
	}
	if _, ok := b.Need.Device["kvm"]; !ok {
		t.Fatalf("resolved box need device kvm missing: %+v", b.Need.Device)
	}
}
