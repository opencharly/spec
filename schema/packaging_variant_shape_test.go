package schema_test

import (
	"strings"
	"testing"
)

// The packaging variant shape follows DESIGN.cue #Packaging (opencharly/opencharly#1408,
// D-CANDY-6): `depend` (core's packages per package format) and `variant: {[name]: {plugin,
// depend}}` on the section; the retired spellings — `variants`, `plugins`,
// `formats.<fmt>.depends` and `default_variant` (D-NAME-1, D-DEF-1) — are rejected.

const packagingHead = `{name: "charly", description: "charly", maintainer: "m <m@example.org>", `

func TestPackagingAcceptsTheVariantShape(t *testing.T) {
	body := packagingHead + `
		depend: {deb: ["git"], pac: ["git"]},
		variant: {
			charly: {description: "the default plugin set", plugin: ["plugin-doctor", "plugin-vm"]},
			cloud: {description: "a cloud session", plugin: ["plugin-doctor"], depend: ["plugin-refs"]},
		},
		formats: {archlinux: {optdepends: {kubectl: "Kubernetes deploys"}}},
	}`
	if err := defShape(t, "#Packaging", body); err != nil {
		t.Fatalf("the DESIGN variant shape is rejected: %v", err)
	}
}

func TestPackagingRejectsTheRetiredSpellings(t *testing.T) {
	cases := map[string]string{
		"variants":              packagingHead + `variants: {charly: {description: "d", plugin: ["plugin-doctor"]}}}`,
		"plugins":               packagingHead + `variant: {charly: {description: "d", plugins: ["plugin-doctor"]}}}`,
		"formats.<fmt>.depends": packagingHead + `formats: {deb: {depends: ["git"]}}}`,
		"default_variant":       packagingHead + `formats: {deb: {default_variant: "charly"}}}`,
	}
	for name, body := range cases {
		err := defShape(t, "#Packaging", body)
		if err == nil {
			t.Errorf("%s: the retired spelling was accepted", name)
			continue
		}
		if !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("%s: rejected, but not as a closed-struct violation: %v", name, err)
		}
	}
}
