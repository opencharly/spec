package schema_test

import "testing"

// TestBoxRefusesRetiredStartingPointFields pins DESIGN §14.1 / D-IR-7 on the shipped contract: a
// box starts from `from:` naming a source or box and names its builders with `build_with:` keyed by
// a build-time manager. Every starting-point field DESIGN does not write is refused, on #Box and on the image arm.
func TestBoxRefusesRetiredStartingPointFields(t *testing.T) {
	for _, doc := range []string{
		`{base: "quay.io/fedora/fedora:43"}`,
		`{from: "arch-image", distro: ["fedora"]}`,
		`{from: "arch-image", builder: {pixi: "pixi-env"}}`,
		`{from: "arch-image", produce: ["pixi"]}`,
		`{from: "arch-image", bootstrap_builder_image: "arch-builder"}`,
		`{from: "arch-image", build: ["pac"]}`,
		`{from: "builder:pac"}`,
		`{from: "arch-image", build_with: {helm: "helm-builder"}}`,
	} {
		if err := unify(t, "#Box", doc); err == nil {
			t.Errorf("#Box accepted a starting-point field DESIGN does not write, or an invalid shape: %s", doc)
		}
	}
	if err := unify(t, "#Image", `{base: "arch-image"}`); err == nil {
		t.Error("#Image accepted a base: starting point")
	}
	for _, doc := range []string{
		`{from: "arch-image", build_with: {pixi: "pixi-env"}}`,
		`{from: "arch-image", build_with: {mise: "mise-builder"}}`,
		`{from: "arch-image", build_with: {flatpak: "flatpak-builder"}}`,
	} {
		if err := unify(t, "#Image", doc); err != nil {
			t.Errorf("#Image refused a box starting from a source with a builder (%s): %v", doc, err)
		}
	}
}
