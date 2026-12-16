package spec

import "maps"

// builder_resolve.go — box builder resolution: the pure value computation over loaded spec types
// giving a box the builder node each build-time manager uses (DESIGN D-IR-7). A box names them with
// `build_with:`, and inherits its origin's (`from:`) where it names none: nearest first, so a box's
// own entry wins over any it inherits. The BUILD behavior (ResolveBox/ResolveAllBox) stays in
// buildkit.

// boxBuildWith returns a box's own build_with map as a BuilderMap.
func boxBuildWith(bw map[string]Ref) BuilderMap {
	if len(bw) == 0 {
		return nil
	}
	out := make(BuilderMap, len(bw))
	for manager, ref := range bw {
		out[manager] = string(ref)
	}
	return out
}

// ResolveEffectiveBuilder computes an image's effective builder map: its origin chain's entries
// (least specific, root last) overlaid with its own build_with (most specific), then self-references
// filtered. EVERY builder-consuming path calls this so resolution can never drift.
func ResolveEffectiveBuilder(cfg *Config, name string, imgBuilder BuilderMap) BuilderMap {
	out := make(BuilderMap)
	seen := map[string]bool{name: true}
	cur := name
	for {
		img, ok := cfg.BoxConfig(cur)
		if !ok {
			break
		}
		next := string(img.From)
		if next == "" || seen[next] {
			break
		}
		seen[next] = true
		origin, ok := cfg.BoxConfig(next)
		if !ok || !origin.IsEnabled() {
			break
		}
		for manager, ref := range boxBuildWith(origin.Build_with) {
			if _, set := out[manager]; !set {
				out[manager] = ref
			}
		}
		cur = next
	}
	maps.Copy(out, imgBuilder)
	for manager, b := range out {
		if b == name {
			delete(out, manager)
		}
	}
	return out
}

// EffectiveBuilderForBox computes the builder node refs an image builds against, from a RAW
// BoxConfig — the FETCH-path counterpart to ResolveBox's resolved-value path. Both end at the ONE
// canonical ResolveEffectiveBuilder.
func EffectiveBuilderForBox(cfg *Config, name string, img BoxConfig) BuilderMap {
	return ResolveEffectiveBuilder(cfg, name, boxBuildWith(img.Build_with))
}
