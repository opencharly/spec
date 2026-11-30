package volumeplace

import (
	"path/filepath"

	"github.com/opencharly/spec/hostenv"
	"github.com/opencharly/spec/spec"
	"github.com/opencharly/spec/volname"
)

// volume_placement.go — the ONE implementation of how a declared volume's label entry pairs
// with the local placement that names it, and of where an explicit placement puts the bytes on
// the host (D-VOL-2). Two callers share it and differ only in their naming policy:
//
//   - sdk/deploykit (the deploy-time resolver) derives each label's placement key from the
//     normalized deploy name, so a from-box deploy's prefixed label still pairs;
//   - charly's overlay prep strips the image label's own box scope (`charly-<box>-<name>`),
//     recovering the authored name the local placement uses (AuthoredLabelName).
//
// Each caller keeps only its loop over the index; no caller re-implements the rule.

// LabelPlacement is one label volume entry beside the local placement that names it. Found is
// false when the deploy names no placement for that label — the label then keeps its default
// backing, which is the caller's branch, not a pairing failure.
type LabelPlacement struct {
	Label     spec.VolumeMount
	Placement spec.DeployVolume
	Found     bool
}

// IndexPlacements indexes each label volume against the placements by name. nameOf derives the
// placement key from a label entry (the authored name, or the deploy-normalized one), so the
// naming policy stays with the caller while the pairing rule lives here. Every label gets an
// entry, in label order.
func IndexPlacements(labelVolumes []spec.VolumeMount, deployVolumes []spec.DeployVolume, nameOf func(spec.VolumeMount) string) []LabelPlacement {
	out := make([]LabelPlacement, 0, len(labelVolumes))
	if len(labelVolumes) == 0 {
		return out
	}
	byName := make(map[string]spec.DeployVolume, len(deployVolumes))
	for _, dv := range deployVolumes {
		byName[dv.Name] = dv
	}
	for _, lv := range labelVolumes {
		dv, ok := byName[nameOf(lv)]
		out = append(out, LabelPlacement{Label: lv, Placement: dv, Found: ok})
	}
	return out
}

// ExplicitHostPath returns the host location an explicit placement names, and whether it names
// one at all. A placement without host: derives its location from the deploy key, which is the
// caller's concern; an encrypted placement places its plaintext mount point under the named
// directory. `~` and the XDG tokens expand through the module's one resolver (D-STORE-1).
func ExplicitHostPath(dv spec.DeployVolume) (string, bool) {
	if dv.Host == "" {
		return "", false
	}
	host := hostenv.ExpandHostHome(dv.Host)
	if dv.Type == "encrypted" {
		host = filepath.Join(host, "plain")
	}
	return host, true
}

// ParentVolumesFrom returns the (host path, container path) pairs a nested deploy's overlay
// build needs, for the placements that name an explicit host: the label supplies the container
// path (the layer owns it, D-VOL-1) and the placement the host path (D-VOL-2). The label carries
// the realized, image-box-scoped name (`charly-<box>-<name>`), so the pairing key strips that
// scope (AuthoredLabelName) to reach the name the operator wrote in the local placement.
func ParentVolumesFrom(labelVolumes []spec.VolumeMount, deployVolumes []spec.DeployVolume, imageBox string) []spec.ParentVolume {
	var out []spec.ParentVolume
	for _, p := range IndexPlacements(labelVolumes, deployVolumes, AuthoredLabelName(imageBox)) {
		if !p.Found {
			continue
		}
		if host, ok := ExplicitHostPath(p.Placement); ok {
			out = append(out, spec.ParentVolume{Host: host, ContainerPath: p.Label.ContainerPath})
		}
	}
	return out
}

// AuthoredLabelName is the label-side naming policy: it recovers the authored volume name from
// the image label's realized name by stripping the image box's scope (volname's rule).
func AuthoredLabelName(imageBox string) func(spec.VolumeMount) string {
	return func(lv spec.VolumeMount) string { return volname.BareBoxVolumeName(lv.VolumeName, imageBox) }
}
