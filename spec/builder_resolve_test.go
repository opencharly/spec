package spec

import "testing"

// builder_resolve_test.go — coverage for the builder-map value-primitive cluster relocated
// from sdk/buildkit (config_resolve.go + distro_builder_map.go). Proves the moved code LIVES in
// the spec gate (each test would FAIL without it).

// boxMapOf is the test-local Config.Box populator (mirrors sdk/buildkit's test helper of the same
// name — test helpers are package-local, not importable, so each test package redeclares its own).
func boxMapOf(m map[string]BoxConfig) BoxMap {
	out := make(BoxMap, len(m))
	for k, v := range m {
		out[k] = EncodeBox(v)
	}
	return out
}

func TestResolveEffectiveBuilder_Precedence(t *testing.T) {
	cfg := &Config{
		Box: boxMapOf(map[string]BoxConfig{
			"pixi-builder":   {Require: []string{}},
			"custom-builder": {Require: []string{}},
			"base":           {Require: []string{}, Builder: BuilderMap{"pixi": "pixi-builder"}},
		}),
	}
	// A ROOT-local base contributes its builder map (no document-wide default exists, D-DEF-2).
	out := ResolveEffectiveBuilder(cfg, "app", nil, "base", false, BuilderMap{"npm": "custom-builder"})
	if out.BuilderFor("pixi") != "pixi-builder" {
		t.Errorf("pixi = %q, want pixi-builder (inherited from the base)", out.BuilderFor("pixi"))
	}
	if out.BuilderFor("npm") != "custom-builder" {
		t.Errorf("npm = %q, want custom-builder (per-image override)", out.BuilderFor("npm"))
	}
	// Self-reference filtered.
	self := ResolveEffectiveBuilder(cfg, "pixi-builder", nil, "base", false, nil)
	if self.HasBuilder("pixi") {
		t.Errorf("self-referencing builder should be filtered, got %v", self)
	}
}
