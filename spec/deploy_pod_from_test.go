package spec

import (
	"strings"
	"testing"
)

// TestPodFromNamesItsBox pins that a pod's `from:` that names no other pod is the box it runs,
// carried resolved to its readers, and that one naming another pod is refused: an instance takes
// no box from its source (spec#655).
func TestPodFromNamesItsBox(t *testing.T) {
	deploy := map[string]DeployNode{
		"web":   {Target: "pod", From: "web-box"},
		"self":  {Target: "pod", From: "self"},
		"other": {Target: "pod", From: "web"},
	}
	if err := ResolvePodBox(map[string]DeployNode{"web": deploy["web"], "self": deploy["self"]}); err != nil {
		t.Fatalf("a pod naming its box with from: was refused: %v", err)
	}
	if err := ResolvePodBox(deploy); err == nil || !strings.Contains(err.Error(), "names another pod") {
		t.Fatalf("other: want the instance refusal, got %v", err)
	}
	if got := deploy["web"].Image; got != "web-box" {
		t.Errorf("web: resolved box = %q, want web-box", got)
	}
	if got := deploy["self"].Image; got != "self" {
		t.Errorf("self: a deployment named like its box resolved %q, want self", got)
	}
	if got := deploy["other"].Image; got != "" {
		t.Errorf("other: an instance of a pod resolved the box %q from a deployment name", got)
	}
}

// TestPodWithoutFromIsRefused pins that a leaf pod naming nothing is refused by name.
func TestPodWithoutFromIsRefused(t *testing.T) {
	err := ResolvePodBox(map[string]DeployNode{"bare": {Target: "pod"}})
	if err == nil {
		t.Fatal("a pod with no from: was accepted")
	}
}
