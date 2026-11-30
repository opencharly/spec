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

// SharedVolumeMarker is the reserved namespace of a shared volume: one named volume, bind
// store or encrypted store per image box, mounted by every deployment of it.
const SharedVolumeMarker = "charly-shared-"

// SharedVolumePrefix is the realized prefix of every shared volume of imageBox.
func SharedVolumePrefix(imageBox string) string { return SharedVolumeMarker + imageBox + "-" }

// SharedVolumeName is the realized name of the shared volume `name` of imageBox.
func SharedVolumeName(imageBox, name string) string { return SharedVolumePrefix(imageBox) + name }

// IsSharedVolumeName reports whether name is in the reserved shared namespace.
func IsSharedVolumeName(name string) bool { return strings.HasPrefix(name, SharedVolumeMarker) }
