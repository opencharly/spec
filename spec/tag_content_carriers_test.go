package spec

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestTagPkgConfigCarriesContentPerTag is the coverage for opencharly/sdk#893: DESIGN gives an
// `os_override:` section the same `#Content` fields as the candy itself, so the build model's tag
// section must carry them rather than drop them at load. TestGenReproducible only proves the
// generated file matches the schema; this test fails on the pre-change model because the fields
// do not exist there.
func TestTagPkgConfigCarriesContentPerTag(t *testing.T) {
	typ := reflect.TypeOf(TagPkgConfig{})
	for f, key := range map[string]string{
		"PackageRepo": "package_repo",
		"File":        "file",
		"PathAppend":  "path_append",
		"Vars":        "var",
		"Service":     "service",
		"User":        "user",
		"Mount":       "mount",
		"Export":      "export",
	} {
		sf, ok := typ.FieldByName(f)
		if !ok {
			t.Fatalf("spec.TagPkgConfig has no %s field: an os_override section's %s: content is dropped at load", f, key)
		}
		if tag := sf.Tag.Get("yaml"); !strings.HasPrefix(tag, key+",") && tag != key {
			t.Errorf("spec.TagPkgConfig.%s yaml tag = %q, want the authored wire key %q", f, tag, key)
		}
	}

	const doc = `package: [base-pkg]
file:
  /etc/foo.conf: {content: "x"}
service:
  foo: {exec: "/usr/bin/foo"}
`
	var cfg TagPkgConfig
	if err := yaml.Unmarshal([]byte(doc), &cfg); err != nil {
		t.Fatalf("unmarshal tag section: %v", err)
	}
	content := cfg.File["/etc/foo.conf"].Content
	if content == nil || *content != "x" {
		t.Errorf("TagPkgConfig.File = %#v, want /etc/foo.conf with content x", cfg.File)
	}
	if len(cfg.Service) != 1 || cfg.Service["foo"].Exec != "/usr/bin/foo" {
		t.Errorf("TagPkgConfig.Service = %#v, want foo with exec /usr/bin/foo", cfg.Service)
	}
	if len(cfg.Raw) != 0 {
		t.Errorf("tag content landed in Raw (%#v) instead of the typed fields", cfg.Raw)
	}
}
