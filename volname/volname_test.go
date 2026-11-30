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
