package container

// need_label_test.go — the ai.opencharly.need label (D-HW-1, D-CAP-6): the box's declared need
// baked by the build render and read back into BoxMetadata.Need, so a deploy plugin grants from
// the need instead of from detection.

import (
	"testing"

	"github.com/opencharly/spec/spec"
)

func TestExtractMetadata_NeedLabel(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelVersion: "2026.001.0000",
			spec.LabelBox:     "gpu-image",
			spec.LabelNeed:    `{"gpu":{"amd":{"memory":"8G"}},"device":{"kvm":{}}}`,
		}, nil
	}
	meta, err := ExtractMetadata("podman", "gpu-image")
	if err != nil {
		t.Fatalf("ExtractMetadata must decode the need label: %v", err)
	}
	if got := meta.Need.Gpu["amd"].Memory; got != "8G" {
		t.Fatalf("meta.Need.Gpu[amd].Memory = %q, want 8G", got)
	}
	if _, ok := meta.Need.Device["kvm"]; !ok {
		t.Fatalf("meta.Need.Device[kvm] missing: %+v", meta.Need.Device)
	}
}

func TestExtractMetadata_NeedLabelMalformed(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelVersion: "2026.001.0000",
			spec.LabelBox:     "bad-need",
			spec.LabelNeed:    `{"gpu":`,
		}, nil
	}
	if _, err := ExtractMetadata("podman", "bad-need"); err == nil {
		t.Fatal("a malformed need label must fail the extraction, not decode to an empty need")
	}
}
