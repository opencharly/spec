package spec

// baked_label_need_test.go — the BUILD-side carrier (D-HW-1, D-CAP-6): #BakedLabelSet carries
// the box's declared need, so the render's label writer can emit ai.opencharly.need and the
// deploy-side reader (container.ExtractMetadata) can read it back into BoxMetadata.Need.

import (
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestBakedLabelSetCarriesNeed(t *testing.T) {
	schema := loadVmSchema(t)
	val := `{version: "2026.001.0000", box: "x", uid: 1000, gid: 1000, user: "u", home: "/home/u", need: {gpu: {nvidia: {memory: "8G"}}}}`
	if err := validateDef(t, schema, "#BakedLabelSet", val); err != nil {
		t.Fatalf("#BakedLabelSet with a need: %v", err)
	}

	var b BakedLabelSet
	if err := yaml.Unmarshal([]byte("version: \"2026.001.0000\"\nbox: x\nuid: 1000\ngid: 1000\nuser: u\nhome: /home/u\nneed:\n  gpu:\n    nvidia:\n      memory: 8G\n"), &b); err != nil {
		t.Fatalf("decode a baked label set's need: %v", err)
	}
	if got := b.Need.Gpu["nvidia"].Memory; got != "8G" {
		t.Fatalf("baked label set gpu nvidia memory = %q, want 8G", got)
	}
}
