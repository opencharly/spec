package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// #PortRange (DESIGN D-PUB-3) is an inclusive range inside the port space whose upper bound is
// never below its lower one; #Publication's port is a number of that space or `auto`, and its address
// is a hostname (D-PUB-1).
func TestPortRangeAndPublicationConstraints(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	check := func(def, lit string) error {
		u := v.LookupPath(cue.ParsePath(def)).Unify(ctx.CompileString(lit))
		if u.Err() != nil {
			return u.Err()
		}
		return u.Validate(cue.Concrete(true))
	}
	for _, ok := range []string{"from: 40000, to: 49999", "from: 41235, to: 41235"} {
		if err := check("#PortRange", ok); err != nil {
			t.Errorf("#PortRange {%s} rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"from: 50000, to: 40000", "from: 0, to: 10", "from: 1, to: 70000", "from: 40000"} {
		if check("#PortRange", bad) == nil {
			t.Errorf("#PortRange {%s} accepted", bad)
		}
	}
	for _, ok := range []string{"port: 41235", `port: "auto"`, "", `address: "0.0.0.0"`} {
		if err := check("#Publication", ok); err != nil {
			t.Errorf("#Publication {%s} rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"port: 0", "port: 70000", `port: "any"`, `address: "not a host"`} {
		if check("#Publication", bad) == nil {
			t.Errorf("#Publication {%s} accepted", bad)
		}
	}
}
