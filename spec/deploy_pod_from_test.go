package spec

import "testing"

// TestPodFromNamesItsBox pins D-DEP-9 for a pod: a `from:` that names no other pod is the box the
// pod runs, carried resolved to its readers; one that names another pod is an instance.
func TestPodFromNamesItsBox(t *testing.T) {
	deploy := map[string]DeployNode{
		"web":   {Target: "pod", From: "web-box"},
		"self":  {Target: "pod", From: "self"},
		"other": {Target: "pod", From: "web"},
	}
	if err := ValidateDeployRequiresBox(map[string]DeployNode{"web": deploy["web"], "self": deploy["self"]}); err != nil {
		t.Fatalf("a pod naming its box with from: was refused: %v", err)
	}
	if err := ValidateDeployRequiresBox(deploy); err == nil {
		t.Fatal("an instance without a resolved box was accepted")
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
	err := ValidateDeployRequiresBox(map[string]DeployNode{"bare": {Target: "pod"}})
	if err == nil {
		t.Fatal("a pod with no from: was accepted")
	}
}
