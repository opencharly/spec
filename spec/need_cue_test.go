package spec

import (
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestNeedGpuShape exercises D-HW-9/D-HW-11's gpu need on the contract's #Size grammar: a
// vendorless need (`gpu: {}`, any GPU), a per-vendor need with the device memory it needs and the
// lease field, and a device need (`device: {kvm: {}}`, no field of its own). A vendor outside the
// word table, a malformed memory and a field the device arm does not carry are refused.
func TestNeedGpuShape(t *testing.T) {
	schema := loadVmSchema(t)
	accept := []string{
		`{gpu: {}}`,
		`{gpu: {amd: {memory: "8G"}}}`,
		`{gpu: {nvidia: {memory: "4G", exclusive: true}}}`,
		`{gpu: {intel: {}}}`,
		`{device: {kvm: {}}}`,
	}
	for _, val := range accept {
		if err := validateDef(t, schema, "#Need", val); err != nil {
			t.Fatalf("%s: refused with %v, want acceptance", val, err)
		}
	}
	reject := []string{
		`{gpu: {bogusvendor: {}}}`,
		`{gpu: {amd: {memory: "huge"}}}`,
		`{device: {kvm: {memory: "8G"}}}`,
	}
	for _, val := range reject {
		if err := validateDef(t, schema, "#Need", val); err == nil {
			t.Fatalf("%s: accepted, want a refusal", val)
		}
	}
}

// TestDeployAndBoxMetadataCarryNeed proves the projection: a deployment and a box's metadata each
// carry the need (D-CAP-6, D-HW-1), and the generated Go types keep every entry.
func TestDeployAndBoxMetadataCarryNeed(t *testing.T) {
	schema := loadVmSchema(t)
	if err := validateDef(t, schema, "#Deploy", `{description: "a deploy", need: {gpu: {nvidia: {memory: "8G"}}}}`); err != nil {
		t.Fatalf("#Deploy with a gpu need: %v", err)
	}
	if err := validateDef(t, schema, "#BoxMetadata", `{need: {gpu: {amd: {memory: "8G"}}}}`); err != nil {
		t.Fatalf("#BoxMetadata with a gpu need: %v", err)
	}

	var d Deploy
	if err := yaml.Unmarshal([]byte("need:\n  gpu:\n    amd:\n      memory: 8G\n"), &d); err != nil {
		t.Fatalf("decode a deploy's need: %v", err)
	}
	wantJSON(t, "deploy need", d.Need, `{"gpu":{"amd":{"memory":"8G"}}}`)

	var m BoxMetadata
	if err := yaml.Unmarshal([]byte("need:\n  device:\n    kvm: {}\n"), &m); err != nil {
		t.Fatalf("decode a box need: %v", err)
	}
	wantJSON(t, "box need", m.Need, `{"device":{"kvm":{}}}`)

	// any GPU is a need, and no GPU need is none (D-HW-9)
	var anyGPU Deploy
	if err := yaml.Unmarshal([]byte("need:\n  gpu: {}\n"), &anyGPU); err != nil {
		t.Fatalf("decode a need of any gpu: %v", err)
	}
	wantJSON(t, "a need of any gpu", anyGPU.Need, `{"gpu":{}}`)
}
