package climodel

import (
	"cuelang.org/go/cue"
	"github.com/opencharly/spec/spec"
	"strings"
	"testing"
)

func TestDocumentImportReferenceShapes(t *testing.T) {
	key := "sha256:" + strings.Repeat("a", 64)
	foreign := func(repo, release, digest string) map[string]any {
		return map[string]any{"repo": repo, "release": release, "digest": digest}
	}
	for _, tc := range []struct {
		name  string
		value any
		valid bool
	}{
		{"github_manifest", "@github.com/opencharly/sdk:v2026.349.1852", true},
		{"github_without_tag", "@github.com/opencharly/sdk", false},
		{"github_as_map", foreign("github.com/opencharly/sdk", "v2026.349.1852", key), false},
		{"foreign_pinned_map", foreign("git.example.org/opencharly/sdk", "v2026.349.1852", key), true},
		{"foreign_malformed_release", foreign("git.example.org/opencharly/sdk", "invalid", key), false},
		{"foreign_malformed_digest", foreign("git.example.org/opencharly/sdk", "v2026.349.1852", "sha256:bad"), false},
		{"foreign_missing_digest", map[string]any{"repo": "git.example.org/opencharly/sdk", "release": "v2026.349.1852"}, false},
		{"foreign_unqualified", foreign("opencharly/sdk", "v2026.349.1852", key), false},
		{"local_path", map[string]any{"path": "../base"}, true},
		{"empty_local_path", map[string]any{"path": ""}, false},
		{"mixed_local_and_pin", map[string]any{"path": "../base", "release": "v2026.349.1852"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateGenerated("#Document", map[string]any{"import": map[string]any{"library": tc.value}})
			t.Logf("import %s accepted=%v", tc.name, err == nil)
			if (err == nil) != tc.valid {
				t.Fatalf("expected valid=%v: %v", tc.valid, err)
			}
		})
	}
}

func TestDocumentPortRangeProjection(t *testing.T) {
	if err := loadGeneratedSchema(); err != nil {
		t.Fatal(err)
	}
	def := generatedSchema.value.LookupPath(cue.MakePath(cue.Def("Document")))
	for _, tc := range []struct {
		name   string
		input  map[string]any
		expect spec.PortRange
		valid  bool
	}{
		{"default", map[string]any{}, spec.PortRange{From: 40000, To: 49999}, true},
		{"explicit", map[string]any{"port_range": map[string]int{"from": 42000, "to": 42001}}, spec.PortRange{From: 42000, To: 42001}, true},
		{"reversed", map[string]any{"port_range": map[string]int{"from": 42001, "to": 42000}}, spec.PortRange{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := generatedSchema.ctx.Encode(tc.input)
			doc := def.Unify(input)
			err := doc.Validate(cue.Concrete(true))
			if (err == nil) != tc.valid {
				t.Fatalf("expected valid=%v: %v", tc.valid, err)
			}
			if !tc.valid {
				t.Logf("port range %s rejected", tc.name)
				return
			}
			var got spec.PortRange
			if err := doc.LookupPath(cue.ParsePath("port_range")).Decode(&got); err != nil || got != tc.expect {
				t.Fatalf("got %+v err=%v, expected %+v", got, err, tc.expect)
			}
			t.Logf("port range %s %d–%d", tc.name, got.From, got.To)
		})
	}
}
