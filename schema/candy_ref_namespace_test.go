package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
)

// TestACandyRefMayBeNamespaced pins DESIGN D-REF-1: a candy of an imported repository is named
// `<namespace>.<name>`, and a name with an empty segment is refused.
func TestACandyRefMayBeNamespaced(t *testing.T) {
	ref := compileShipped(t).LookupPath(cue.ParsePath("#CandyRef"))
	for _, good := range []string{`"socat"`, `"virtualization.virtualization"`, `"a.b.libvirt-group"`} {
		if err := unifiesWith(ref, good); err != nil {
			t.Errorf("#CandyRef refused %s: %v", good, err)
		}
	}
	for _, bad := range []string{`".socat"`, `"socat."`, `"a..b"`, `"A.b"`} {
		if err := unifiesWith(ref, bad); err == nil {
			t.Errorf("#CandyRef accepted %s", bad)
		}
	}
}
