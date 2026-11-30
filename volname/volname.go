// Package volname is the ONE home of the realized name of a SHARED volume: the reserved
// `charly-shared-<image-box>-<name>` namespace (D-VOL-3).
//
// It is the naming half of the volume contract, split from the placement half
// (spec/volumeplace) because the box-metadata decoder needs the name and must not reach
// host-path resolution: volumeplace imports hostenv, hostenv imports container, so a
// container→volumeplace import would close a cycle. This package imports nothing but the
// standard library, so every layer — the decoder, the sdk contract aliases, the plugins —
// can use it.
package volname

import "strings"

// BoxVolumeMarker is the realized prefix of an EXCLUSIVE label volume: the image box scopes it
// in the image label (`charly-<image-box>-<name>`); the deploy key scopes it again at config
// time. The authored name is recovered by stripping this prefix.
const BoxVolumeMarker = "charly-"

// BoxVolumePrefix is the realized prefix of every exclusive label volume of imageBox.
func BoxVolumePrefix(imageBox string) string { return BoxVolumeMarker + imageBox + "-" }

// BoxVolumeName is the realized name of the exclusive label volume `name` of imageBox.
func BoxVolumeName(imageBox, name string) string { return BoxVolumePrefix(imageBox) + name }

// BareBoxVolumeName strips imageBox's realized prefix, returning the authored name. A name
// outside that namespace is returned unchanged.
func BareBoxVolumeName(name, imageBox string) string {
	return strings.TrimPrefix(name, BoxVolumePrefix(imageBox))
}

// SharedVolumeMarker is the reserved namespace of a shared volume: one named volume, bind
// store or encrypted store per image box, mounted by every deployment of it.
const SharedVolumeMarker = "charly-shared-"

// SharedVolumePrefix is the realized prefix of every shared volume of imageBox.
func SharedVolumePrefix(imageBox string) string { return SharedVolumeMarker + imageBox + "-" }

// SharedVolumeName is the realized name of the shared volume `name` of imageBox.
func SharedVolumeName(imageBox, name string) string { return SharedVolumePrefix(imageBox) + name }

// IsSharedVolumeName reports whether name is in the reserved shared namespace.
func IsSharedVolumeName(name string) bool { return strings.HasPrefix(name, SharedVolumeMarker) }
