package spec

import "testing"

// builder_resolve_test.go — coverage for box builder resolution (DESIGN D-IR-7): a box names its
// builder nodes with `build_with:` and inherits its origin's along `from:`; its own entry wins.

// boxMapOf is the test-local Config.Box populator.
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
			"pixi-builder":   {Require: []CandyRef{}},
			"custom-builder": {Require: []CandyRef{}},
			"base":           {Require: []CandyRef{}, Build_with: map[string]Ref{"pixi": "pixi-builder"}},
			"app":            {From: "base", Build_with: map[string]Ref{"npm": "custom-builder"}},
		}),
	}
	// A root-local origin contributes its build_with; the box's own entry wins over it.
	out := EffectiveBuilderForBox(cfg, "app", BoxConfig{From: "base", Build_with: map[string]Ref{"npm": "custom-builder"}})
	if out.BuilderFor("pixi") != "pixi-builder" {
		t.Errorf("pixi = %q, want pixi-builder (inherited from the origin)", out.BuilderFor("pixi"))
	}
	if out.BuilderFor("npm") != "custom-builder" {
		t.Errorf("npm = %q, want custom-builder (own build_with)", out.BuilderFor("npm"))
	}
	// Self-reference filtered.
	self := EffectiveBuilderForBox(cfg, "pixi-builder", BoxConfig{From: "base"})
	if self.HasBuilder("pixi") {
		t.Errorf("self-referencing builder should be filtered, got %v", self)
	}
}
