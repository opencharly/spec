package spec

import (
	"strings"
	"testing"
)

// TestPodFromNamesItsBox pins that a pod's `from:` that names no other pod is the box it runs,
// carried resolved to its readers, and that the name of another pod or vm is not taken as a box.
func TestPodFromNamesItsBox(t *testing.T) {
	deploy := map[string]DeployNode{
		"web":   {Target: "pod", From: "web-box"},
		"self":  {Target: "pod", From: "self"},
		"other": {Target: "pod", From: "web"},
	}
	if err := ResolvePodBox(map[string]DeployNode{"web": deploy["web"], "self": deploy["self"]}); err != nil {
		t.Fatalf("a pod naming its box with from: was refused: %v", err)
	}
	if err := ResolvePodBox(deploy); err == nil || !strings.Contains(err.Error(), "resolves no box") {
		t.Fatalf("other: want the no-box refusal, got %v", err)
	}
	if got := deploy["web"].Image; got != "web-box" {
		t.Errorf("web: resolved box = %q, want web-box", got)
	}
	if got := deploy["self"].Image; got != "self" {
		t.Errorf("self: a deployment named like its box resolved %q, want self", got)
	}
	if got := deploy["other"].Image; got != "" {
		t.Errorf("other: resolved the box %q from a deployment name", got)
	}
}

// TestPodFromNamingAVMIsNotABox pins that a vm deployment's name is not read as a box either.
func TestPodFromNamingAVMIsNotABox(t *testing.T) {
	deploy := map[string]DeployNode{
		"machine": {Target: "vm", From: "cloud-source"},
		"web":     {Target: "pod", From: "machine"},
	}
	if err := ResolvePodBox(deploy); err == nil || !strings.Contains(err.Error(), "resolves no box") {
		t.Fatalf("web: want the no-box refusal, got %v", err)
	}
	if got := deploy["web"].Image; got != "" {
		t.Errorf("web: resolved the box %q from a vm deployment's name", got)
	}
}

// TestPodWithoutFromIsRefused pins that a leaf pod naming nothing is refused by name.
func TestPodWithoutFromIsRefused(t *testing.T) {
	err := ResolvePodBox(map[string]DeployNode{"bare": {Target: "pod"}})
	if err == nil {
		t.Fatal("a pod with no from: was accepted")
	}
}
