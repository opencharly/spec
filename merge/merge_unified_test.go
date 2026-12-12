package merge

import (
	"encoding/json"
	"testing"

	"github.com/opencharly/spec/spec"
)

func ptr[T any](v T) *T { return &v }

// TestMergeRawTemplateMap verifies the root-wins merge semantics for opaque
// substrate-template maps (local after Cutover I). Relocated with
// MergeUnified from sdk/loaderkit/merge.go (#55 C3b), using raw JSON bodies so
// the test carries no charly-core type dependency.
func TestMergeRawTemplateMap(t *testing.T) {
	keep := json.RawMessage(`{"box":"keep"}`)
	drop := json.RawMessage(`{"box":"drop"}`)
	add := json.RawMessage(`{"box":"add"}`)
	dst := map[string]json.RawMessage{"a": keep}
	src := map[string]json.RawMessage{"a": drop, "b": add}
	mergeRawTemplateMap(&dst, src)
	if string(dst["a"]) != string(keep) {
		t.Errorf("existing entry should win: got %s", dst["a"])
	}
	if string(dst["b"]) != string(add) {
		t.Errorf("new entry should be added: %s", dst["b"])
	}
}

// TestMergePluginKindsMap_NameKeyedOverride proves Cutover A's root-wins override on
// the merge itself: uf.PluginKinds is kind→name→body, and merging a source that
// authors the SAME kind+name as the destination yields ONE entry — the destination
// (root/project) wins and the source (embedded/import) is dropped — exactly the
// build-vocab map merge (mergeDistroMap) rule. A new name in the source is gap-filled. (The
// pre-cutover append semantics would have produced two entries for the shared name.)
// Relocated with MergeUnified from sdk/loaderkit/merge_test.go (#55 C3b); exercises
// the MergePluginKindsMap already resident in this spec module.
func TestMergePluginKindsMap_NameKeyedOverride(t *testing.T) {
	dst := map[string]map[string]json.RawMessage{
		"sidecar": {"tailscale": json.RawMessage(`{"image":"project"}`)},
	}
	src := map[string]map[string]json.RawMessage{
		"sidecar": {
			"tailscale": json.RawMessage(`{"image":"embedded"}`), // same name — must NOT override dst
			"redis":     json.RawMessage(`{"image":"embedded"}`), // new name — must be gap-filled
		},
	}
	spec.MergePluginKindsMap(&dst, src)

	sc := dst["sidecar"]
	if len(sc) != 2 {
		t.Fatalf("expected 2 sidecar entries (tailscale override + redis gap-fill), got %d (%v)", len(sc), sc)
	}
	if got := string(sc["tailscale"]); got != `{"image":"project"}` {
		t.Errorf("tailscale not root-wins: got %q, want the project (dst) body", got)
	}
	if got := string(sc["redis"]); got != `{"image":"embedded"}` {
		t.Errorf("redis gap-fill missing/wrong: got %q", got)
	}
}

// TestMergeUnified_CarriesDefaultAndSection — the document's `default:` (#DocumentDefault) and the
// local document's `section:` (#DocumentSection) survive the walk→materialize merge, root-wins as a
// whole. This test FAILS on a merge that does not carry them (dst stays nil), which is how the
// former `defaults.buildkit` vanished (opencharly/charly#1306).
func TestMergeUnified_CarriesDefaultAndSection(t *testing.T) {
	src := &spec.UnifiedFile{
		Default: &spec.DocumentDefault{ImageRegistry: "ghcr.io/opencharly"},
		Section: &spec.DocumentSection{
			Build:      &spec.BuildSection{Concurrency: ptr(2), Daemon: &spec.Buildkit{ReservedSpace: "50GB"}},
			Operations: &spec.OperationsSection{Retention: &spec.Retention{Image: ptr(3)}},
		},
	}
	dst := &spec.UnifiedFile{}
	MergeUnified(dst, src, "/proj")
	if dst.Default == nil || dst.Default.ImageRegistry != "ghcr.io/opencharly" {
		t.Fatalf("the authored default was dropped by the merge: %+v", dst.Default)
	}
	if dst.Section == nil || dst.Section.Build == nil || *dst.Section.Build.Concurrency != 2 ||
		dst.Section.Build.Daemon.ReservedSpace != "50GB" || *dst.Section.Operations.Retention.Image != 3 {
		t.Fatalf("the authored section was dropped by the merge: %+v", dst.Section)
	}

	// Root-wins: a dst that already states them keeps its own.
	own := &spec.UnifiedFile{
		Default: &spec.DocumentDefault{ImageRegistry: "registry.example/own"},
		Section: &spec.DocumentSection{Build: &spec.BuildSection{Concurrency: ptr(9)}},
	}
	MergeUnified(own, src, "/proj")
	if own.Default.ImageRegistry != "registry.example/own" || *own.Section.Build.Concurrency != 9 {
		t.Fatalf("the root document's default and section must win: %+v %+v", own.Default, own.Section.Build)
	}
}

// TestMergeUnified_PluginDeclarationsUnionByName — an import adds its declarations; a name the
// destination already declares keeps the destination's reference.
func TestMergeUnified_PluginDeclarationsUnionByName(t *testing.T) {
	dst := &spec.UnifiedFile{Plugin: map[string]spec.PluginRef{"a": {Release: "v2026.001.0000"}}}
	src := &spec.UnifiedFile{Plugin: map[string]spec.PluginRef{"a": {Release: "v2026.002.0000"}, "b": {Release: "v2026.003.0000"}}}
	MergeUnified(dst, src, "")
	if dst.Plugin["a"].Release != "v2026.001.0000" || dst.Plugin["b"].Release != "v2026.003.0000" {
		t.Fatalf("merged plugin declarations = %+v", dst.Plugin)
	}
}
