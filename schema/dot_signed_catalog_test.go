package schema_test

import (
	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"maps"
	"testing"
)

func TestOneSignedPackageCatalog(t *testing.T) {
	ctx := cuecontext.New()

	const extra = "\n#TestManagerParity: {for k, r in _manager {(k): r.time}}\n"
	design := ctx.CompileString(designCue(t) + extra)

	if err := design.Err(); err != nil {
		t.Fatal(err)
	}
	localSrc := concatSchema(t)
	local := ctx.CompileString(localSrc + extra)
	if err := local.Err(); err != nil {
		t.Fatal(err)
	}

	table := cue.ParsePath("#TestManagerParity")
	var want, got map[string]string
	if err := design.LookupPath(table).Decode(&want); err != nil {
		t.Fatal(err)
	}
	if err := local.LookupPath(table).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(want) == 0 || !maps.Equal(want, got) {
		t.Fatalf("manager table drift: signed=%v compiled=%v", want, got)
	}

	for _, tc := range []struct {
		name, def, body string
		signed          bool
	}{
		{"candy uses a content manager", "#Candy", `{description:"fixture",package:["npm:fixture"]}`, true},
		{"candy takes any manager word", "#Candy", `{description:"fixture",package:["dnf:fixture"]}`, true},
		{"candy refuses a prefix that is no word", "#Candy", `{description:"fixture",package:["Dnf:fixture"]}`, false},
		{"check refuses a manager package", "#PackageCheck", `{name:"npm:fixture"}`, false},
		{"check refuses a manager package for one os", "#PackageCheck", `{name:"fixture",package_map:{arch:"npm:fixture"}}`, false},
		{"check takes the package of an os", "#PackageCheck", `{name:"fixture",package_map:{arch:"fixture-git"}}`, true},
		{"bootstrap uses signed manager", "#OsBootstrap", `{package:["npm:fixture"]}`, true},
		{"bootstrap takes any manager word", "#OsBootstrap", `{package:["dnf:fixture"]}`, true},
		{"bootstrap refuses a prefix that is no word", "#OsBootstrap", `{package:["Dnf:fixture"]}`, false},
		{"bootstrap still accepts bare name", "#OsBootstrap", `{package:["fixture"]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := design.LookupPath(cue.ParsePath(tc.def)).Unify(ctx.CompileString(tc.body)).Validate(cue.Concrete(true))
			if (want == nil) != tc.signed {
				t.Fatalf("incorrect signed fixture: %v", want)
			}
			got := defShape(t, tc.def, tc.body)
			t.Logf("signed_accept=%t candidate_accept=%t", want == nil, got == nil)
			if (want == nil) != (got == nil) {
				t.Fatalf("different vocab: %v", got)
			}
		})
	}
}
