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
