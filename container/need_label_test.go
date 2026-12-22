package container

// need_label_test.go — the ai.opencharly.need label (D-HW-1, D-CAP-6): an
// ai.opencharly.need label VALUE is parsed into BoxMetadata.Need, so a deploy plugin can
// grant from the need instead of from detection.

import (
	"reflect"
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
	want := spec.Need{"gpu": map[string]any{"amd": map[string]any{"memory": "8G"}}, "device": map[string]any{"kvm": map[string]any{}}}
	if !reflect.DeepEqual(meta.Need, want) {
		t.Fatalf("meta.Need = %v, want %v", meta.Need, want)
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
