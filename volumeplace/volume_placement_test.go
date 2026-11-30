package volumeplace

import (
	"reflect"
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

func TestIndexPlacements(t *testing.T) {
	labels := []spec.VolumeMount{
		{VolumeName: "project", ContainerPath: "/workspace"},
		{VolumeName: "cache", ContainerPath: "/cache"},
		{VolumeName: "unplaced", ContainerPath: "/nowhere"},
	}
	placements := []spec.DeployVolume{
		{Name: "project", Type: "bind", Host: "/srv/project"},
		{Name: "cache", Type: "volume"},
		{Name: "stray", Type: "bind", Host: "/srv/stray"},
	}

	t.Run("authored-name pairing, every label indexed in order", func(t *testing.T) {
		got := IndexPlacements(labels, placements, AuthoredVolumeName)
		if len(got) != 3 {
			t.Fatalf("got %d entries, want 3 (one per label): %+v", len(got), got)
		}
		if !got[0].Found || got[0].Placement.Host != "/srv/project" {
			t.Errorf("entry[0] = %+v", got[0])
		}
		if !got[1].Found || got[1].Placement.Type != "volume" {
			t.Errorf("entry[1] = %+v", got[1])
		}
		if got[2].Found || got[2].Label.VolumeName != "unplaced" {
			t.Errorf("unplaced label must be present but not found: %+v", got[2])
		}
	})

	t.Run("caller naming policy strips the deploy prefix", func(t *testing.T) {
		prefixed := []spec.VolumeMount{
			{VolumeName: "charly-parent-abc-project", ContainerPath: "/workspace"},
		}
		strip := func(lv spec.VolumeMount) string { return strings.TrimPrefix(lv.VolumeName, "charly-parent-abc-") }
		got := IndexPlacements(prefixed, placements, strip)
		if len(got) != 1 || !got[0].Found || got[0].Placement.Name != "project" {
			t.Fatalf("got %+v, want the project placement", got)
		}
		// The authored-name policy deliberately does NOT strip, so a prefixed label is
		// unpaired: the naming policy is the caller's, the pairing rule is this one.
		if got := IndexPlacements(prefixed, placements, AuthoredVolumeName); len(got) != 1 || got[0].Found {
			t.Errorf("authored policy paired a prefixed label: %+v", got)
		}
	})

	t.Run("empty inputs", func(t *testing.T) {
		if got := IndexPlacements(nil, placements, AuthoredVolumeName); len(got) != 0 {
			t.Errorf("nil labels indexed: %+v", got)
		}
		got := IndexPlacements(labels, nil, AuthoredVolumeName)
		if len(got) != len(labels) {
			t.Fatalf("got %d entries, want %d", len(got), len(labels))
		}
		for _, p := range got {
			if p.Found {
				t.Errorf("no placements, but %q was found: %+v", p.Label.VolumeName, p)
			}
		}
	})
}

func TestExplicitHostPath(t *testing.T) {
	t.Setenv("HOME", "/home/t")
	// A token-free path keeps the XDG substitution out of the assertion.
	cases := []struct {
		name string
		dv   spec.DeployVolume
		host string
		ok   bool
	}{
		{"no host", spec.DeployVolume{Name: "v", Type: "bind"}, "", false},
		{"named volume without host", spec.DeployVolume{Name: "v"}, "", false},
		{"bind host", spec.DeployVolume{Name: "v", Type: "bind", Host: "/srv/project"}, "/srv/project", true},
		{"volume type with host", spec.DeployVolume{Name: "v", Type: "volume", Host: "/srv/store"}, "/srv/store", true},
		{"home token", spec.DeployVolume{Name: "v", Type: "bind", Host: "~/models"}, "/home/t/models", true},
		{"encrypted adds the plain mount point", spec.DeployVolume{Name: "v", Type: "encrypted", Host: "/srv/secret"}, "/srv/secret/plain", true},
		{"encrypted home token", spec.DeployVolume{Name: "v", Type: "encrypted", Host: "~/secret"}, "/home/t/secret/plain", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, ok := ExplicitHostPath(tc.dv)
			if ok != tc.ok || host != tc.host {
				t.Errorf("ExplicitHostPath(%+v) = %q,%v; want %q,%v", tc.dv, host, ok, tc.host, tc.ok)
			}
		})
	}
}

func TestParentVolumesFrom(t *testing.T) {
	labels := []spec.VolumeMount{
		{VolumeName: "project", ContainerPath: "/workspace"},
		{VolumeName: "secret", ContainerPath: "/secret"},
		{VolumeName: "default-bind", ContainerPath: "/default"},
		{VolumeName: "cache", ContainerPath: "/cache"},
	}
	placements := []spec.DeployVolume{
		{Name: "project", Type: "bind", Host: "/srv/project"},
		{Name: "secret", Type: "encrypted", Host: "/srv/secret"},
		{Name: "default-bind", Type: "bind"},
		{Name: "cache", Type: "volume"},
	}

	got := ParentVolumesFrom(labels, placements)
	want := []spec.ParentVolume{
		{Host: "/srv/project", ContainerPath: "/workspace"},
		{Host: "/srv/secret/plain", ContainerPath: "/secret"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParentVolumesFrom = %+v, want %+v", got, want)
	}

	// A placement with no label (or a label with no placement) contributes nothing.
	if got := ParentVolumesFrom(nil, placements); len(got) != 0 {
		t.Errorf("no labels produced %+v", got)
	}
	if got := ParentVolumesFrom(labels, nil); len(got) != 0 {
		t.Errorf("no placements produced %+v", got)
	}
}
