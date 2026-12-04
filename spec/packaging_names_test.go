package spec

import (
	"slices"
	"testing"
)

func TestPackagingNamesFollowTheVariantRule(t *testing.T) {
	p := &Packaging{Name: "charly", Variant: map[string]*PackagingVariant{"charly": {}, "full": {}}}
	if got := p.PackageNames(); !slices.Equal(got, []string{"charly", "charly-full"}) {
		t.Fatalf("PackageNames = %v", got)
	}
	for pkg, want := range map[string]string{"charly": "charly", "charly-full": "full"} {
		if v, ok := p.VariantOf(pkg); !ok || v != want {
			t.Fatalf("VariantOf(%q) = %q, %v; want %q", pkg, v, ok, want)
		}
	}
	if _, ok := p.VariantOf("charly-other"); ok {
		t.Fatal("VariantOf matched a package the family does not build")
	}
	if (*Packaging)(nil).PackageNames() != nil {
		t.Fatal("a nil section names packages")
	}
}
