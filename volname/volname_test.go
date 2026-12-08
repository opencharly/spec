package volname

import "testing"

func TestSharedVolumeName(t *testing.T) {
	if got := SharedVolumeName("check-pod", "cache"); got != "charly-shared-check-pod-cache" {
		t.Errorf("SharedVolumeName = %q", got)
	}
	if got := SharedVolumePrefix("check-pod"); got != "charly-shared-check-pod-" {
		t.Errorf("SharedVolumePrefix = %q", got)
	}
	if SharedVolumeMarker != "charly-shared-" {
		t.Errorf("marker = %q", SharedVolumeMarker)
	}
}

func TestBoxVolumeName(t *testing.T) {
	if got := BoxVolumeName("check-pod", "project"); got != "charly-check-pod-project" {
		t.Errorf("BoxVolumeName = %q", got)
	}
	if got := BoxVolumePrefix("check-pod"); got != "charly-check-pod-" {
		t.Errorf("BoxVolumePrefix = %q", got)
	}
	cases := map[string]string{
		"charly-check-pod-project":  "project",
		"charly-check-pod-storage":  "storage",
		"charly-other-box-project":  "charly-other-box-project", // another box's name is not ours
		"project":                   "project",
		"charly-shared-check-pod-c": "charly-shared-check-pod-c", // the shared namespace is its own rule
	}
	for name, want := range cases {
		if got := BareBoxVolumeName(name, "check-pod"); got != want {
			t.Errorf("BareBoxVolumeName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestVolumeName(t *testing.T) {
	// D-VOL-3: the realized name is the node's D-NEST-4 foreign name, and the engine volume is
	// `charly-<name>`. A foreign name never carries a dot (dots are `--`), so the node's own name
	// passes through unchanged.
	cases := map[string]string{
		"data":     "charly-data",
		"db--data": "charly-db--data",
		"models":   "charly-models",
		"a--b--c":  "charly-a--b--c",
	}
	for node, want := range cases {
		if got := VolumeName(node); got != want {
			t.Errorf("VolumeName(%q) = %q, want %q", node, got, want)
		}
	}

	// The node's foreign name, never the box or the deployment: a box-scoped name would carry a
	// box segment, which D-VOL-3 says no volume name does.
	if got := VolumeName("models"); got == BoxVolumeName("some-box", "models") {
		t.Errorf("VolumeName(%q) = %q carries the box, which D-VOL-3 forbids", "models", got)
	}
}

func TestIsSharedVolumeName(t *testing.T) {
	cases := map[string]bool{
		SharedVolumeName("check-pod", "cache"): true,
		SharedVolumeMarker:                     true, // the bare marker is still in the namespace
		"charly-check-pod-cache":               false,
		"charly-":                              false,
		"":                                     false,
	}
	for name, want := range cases {
		if got := IsSharedVolumeName(name); got != want {
			t.Errorf("IsSharedVolumeName(%q) = %v, want %v", name, got, want)
		}
	}
}
