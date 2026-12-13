package merge

import (
	"encoding/json"

	"github.com/opencharly/spec/spec"
)

// merge_unified.go — the kind-blind document MERGE half of the unified-config loader.
// These are pure map/struct merges over an already-parsed spec.UnifiedFile: no provider
// registry, no plugin round-trip, no charly-core helper. Sliced out of the spec contract
// module's spec/spec catch-all (#55 CHECK-ENGINE cone Option A — the config-loader cone).
// The host materialize (charly/materialize.go) and loaderkit's MaterializeLoadedProject
// replay the walk's documents in order — the root file first, then its flat imports —
// calling merge.MergeUnified for each, so the root file's values are present before any
// import's fields are considered (root-wins). The doc MERGE types (UnifiedFile, DeployNode,
// BoxConfig) stay in spec/spec; the pure merge behavior lives HERE in spec/merge, so
// charly core reaches it WITHOUT importing loaderkit — the same import-purity route
// MaterializeProjectSeams and MergePluginKindsMap already took.

// MergeUnified merges src into dst such that dst's existing values WIN on
// conflict at the same leaf (root-wins). This means when MaterializeLoadedProject
// replays the walk's documents in order (the root file first, then its flat
// imports), the root file's values are already present before any import's
// fields are considered, so root wins.
//
// For included files: the same MergeUnified is called but dst already contains
// the root's values, so those fields stay untouched. src's fields that aren't
// present in dst get copied over. That's the desired semantics.
func MergeUnified(dst, src *spec.UnifiedFile, srcDir string) {
	if src.Version != "" && dst.Version == "" {
		dst.Version = src.Version
	}
	// Root-wins: the root file (merged first) defines the project's repo
	// identity; a flat import declaring `repo:` never overrides it.
	if src.Repo != "" && dst.Repo == "" {
		dst.Repo = src.Repo
	}
	// Plugin declarations union by name; the first declaration wins (root before imports).
	for name, ref := range src.Plugin {
		if _, ok := dst.Plugin[name]; !ok {
			if dst.Plugin == nil {
				dst.Plugin = map[string]spec.PluginRef{}
			}
			dst.Plugin[name] = ref
		}
	}
	// Discover entries concatenate (not overwrite). Resolve relative
	// paths to absolute against srcDir so an included file's discover
	// roots remain anchored to the included file's directory rather
	// than to the eventual root file's directory. Without this, a
	// downstream workspace that `include:`-s an upstream charly.yml
	// would look for upstream's `candy/` inside the workspace tree.
	if len(src.Discover) > 0 {
		dst.Discover = append(dst.Discover, spec.AnchorScanSpecs(src.Discover, srcDir)...)
	}
	mergeRawTemplateMap(&dst.Box, src.Box)
	mergeRawTemplateMap(&dst.Candy, src.Candy)
	// PluginKinds carries every plugin-extracted kind — the build vocabulary
	// (distro/builder/init/resource), the Calamares target, sidecar/agent/module/
	// package-group, AND (K1 unit-1 follow-up) the 4 standalone-substrate-TEMPLATE kinds
	// vm/pod/kubernetes/local (formerly 4 separate mergeRawTemplateMap calls into dedicated
	// fields — now subsumed here too, since they fold into PluginKinds[disc][name] like every
	// other templated kind) — merged once here (root-wins, name-keyed override). The former
	// mergeDistroMap/mergeBuilderMap/mergeInitMap/mergeResourceMap/mergeTargetMap calls
	// are subsumed by this one generic merge.
	spec.MergePluginKindsMap(&dst.PluginKinds, src.PluginKinds)
	mergeDeployMaps(&dst.Deploy, src.Deploy)
	if dst.Provides == nil && src.Provides != nil {
		dst.Provides = src.Provides
	}
	// The document's `default:` and the local document's `section:` are each ONE value of the
	// project, root-wins as a whole like `provides:` — never a per-field merge, so no hand-kept field
	// list can drop a field (the opencharly/charly#1306 defect class). Resolving a node's fields along
	// the defaults chain is core's linker's job (DESIGN D-DEF-3), not this merge's.
	if dst.Default == nil && src.Default != nil {
		dst.Default = src.Default
	}
	if dst.Section == nil && src.Section != nil {
		dst.Section = src.Section
	}
}

// mergeRawTemplateMap root-wins merges an OPAQUE substrate-template map (local
// after the Cutover I de-type): copy a name only when ABSENT in dst. One
// generic helper (R3) — the former typed mergeLocalMap.
func mergeRawTemplateMap(dst *map[string]json.RawMessage, src map[string]json.RawMessage) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = make(map[string]json.RawMessage)
	}
	for k, v := range src {
		if _, exists := (*dst)[k]; !exists {
			(*dst)[k] = v
		}
	}
}

// mergeDeployMaps merges src into dst, dst-wins on name collisions.
// Field-singular cutover: replaces the legacy mergeDeployments which
// took *DeploymentsSection wrappers. Provides now lives at UnifiedFile
// root and is merged separately by MergeUnified.
func mergeDeployMaps(dst *map[string]spec.DeployNode, src map[string]spec.DeployNode) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = make(map[string]spec.DeployNode)
	}
	for k, v := range src {
		if _, exists := (*dst)[k]; !exists {
			(*dst)[k] = v
		}
	}
}
