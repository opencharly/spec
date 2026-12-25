package schema_test

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// The form of DESIGN.cue #Packaging and #PackagingVariant (D-CANDY-6). Every case is put to DESIGN.cue
// too, so a case that DESIGN judges otherwise fails.

func designPackaging(t *testing.T) func(body string) error {
	t.Helper()
	def := cuecontext.New().CompileString(designCue(t)).LookupPath(cue.ParsePath("#Packaging"))
	if !def.Exists() {
		t.Fatal("DESIGN.cue defines no #Packaging")
	}
	return func(body string) error {
		return def.Unify(cuecontext.New().CompileString(body)).Validate(cue.Concrete(true))
	}
}

func TestPackagingTakesTheDesignsForm(t *testing.T) {
	design := designPackaging(t)
	for name, body := range map[string]string{
		"the whole form": `{name: "charly", format: ["deb", "rpm", "pac"],
			depend: {deb: ["podman"], pac: ["podman", "openssh"]},
			variant: {charly: {plugin: ["udev"], depend: ["vm"]}, minimal: {}}}`,
		"the required fields alone": `{name: "charly", format: ["deb"]}`,
	} {
		if err := unifyConcrete(t, "#Packaging", body); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if err := design(body); err != nil {
			t.Errorf("DESIGN.cue: %s: %v", name, err)
		}
	}
}

func TestPackagingRefusesAnythingElse(t *testing.T) {
	design := designPackaging(t)
	const head = `{name: "charly", format: ["deb"], `
	for name, c := range map[string]struct{ body, says string }{
		"no format":                   {`{name: "charly"}`, "required"},
		"no name":                     {`{format: ["deb"]}`, "required"},
		"a format that is none":       {`{name: "charly", format: ["archlinux"]}`, "format"},
		"a format twice":              {`{name: "charly", format: ["deb", "deb"]}`, "format"},
		"a depend of no format":       {head + `depend: {archlinux: ["git"]}}`, "not allowed"},
		"a package twice":             {head + `depend: {deb: ["git", "git"]}}`, "depend"},
		"a plugin twice":              {head + `variant: {charly: {plugin: ["vm", "vm"]}}}`, "plugin"},
		"a description of a variant":  {head + `variant: {charly: {description: "d"}}}`, "not allowed"},
		"a description of its own":    {head + `description: "d"}`, "not allowed"},
		"a maintainer":                {head + `maintainer: "m <m@example.org>"}`, "not allowed"},
		"a homepage":                  {head + `homepage: "https://example.org"}`, "not allowed"},
		"a license":                   {head + `license: "MIT"}`, "not allowed"},
		"metadata of a single format": {head + `formats: {deb: {suggests: ["kind"]}}}`, "not allowed"},
		"a systemd unit":              {head + `systemd: [{name: "u", scope: "user", exec: "/bin/true"}]}`, "not allowed"},
	} {
		if design(c.body) == nil {
			t.Errorf("DESIGN.cue accepts %s", name)
		}
		err := unifyConcrete(t, "#Packaging", c.body)
		if err == nil {
			t.Errorf("%s is accepted", name)
		} else if !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: refused, but not for that: %v", name, err)
		}
	}
}

// TestNoVariantIsNamedDefault: D-DEF-4 keeps that name, which the form of DESIGN.cue does not repeat.
func TestNoVariantIsNamedDefault(t *testing.T) {
	err := unifyConcrete(t, "#Packaging", `{name: "charly", format: ["deb"], variant: {default: {}}}`)
	if err == nil || !strings.Contains(err.Error(), "variant.default") {
		t.Errorf("a variant named default: %v, want a refusal that names it", err)
	}
}
