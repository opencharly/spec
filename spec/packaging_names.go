package spec

import "sort"

// packaging_names.go — the one naming rule of a packaging family (D-CANDY-6), read by the
// package builder and by a check instance's compile alike (D-CHK-4).

// VariantPackageName names the package a variant builds: the variant keyed by the packaging name
// is that name, and every other variant `<v>` is `<name>-<v>`.
func (p *Packaging) VariantPackageName(variant string) string {
	if variant == p.Name {
		return p.Name
	}
	return p.Name + "-" + variant
}

// PackageNames returns every package name the packaging family produces, sorted; nil for a nil
// section.
func (p *Packaging) PackageNames() []string {
	if p == nil {
		return nil
	}
	names := make([]string, 0, len(p.Variant))
	for variant := range p.Variant {
		names = append(names, p.VariantPackageName(variant))
	}
	sort.Strings(names)
	return names
}

// VariantOf returns the variant that builds the package named pkg, and whether one does.
func (p *Packaging) VariantOf(pkg string) (string, bool) {
	if p == nil {
		return "", false
	}
	for variant := range p.Variant {
		if p.VariantPackageName(variant) == pkg {
			return variant, true
		}
	}
	return "", false
}
