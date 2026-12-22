package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// TestCandyFile: a candy's `file:` places each path from exactly one source (D-IR-4).
func TestCandyFile(t *testing.T) {
	conc, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	candy := ctx.CompileString(conc).LookupPath(cue.ParsePath("#Candy"))
	accepted := func(file string) error {
		return candy.Unify(ctx.CompileString(`{description: "d", file: ` + file + `}`)).Validate(cue.Concrete(true))
	}
	for _, file := range []string{
		`{"/etc/a": {content: "x", mode: "0644"}}`,
		`{"/etc/a": {copy: "a.conf", owner: "user"}}`,
		`{"/opt/a": {dir: true}}`,
		`{"${HOME}/.a": {content: "x", scope: "user"}}`,
		`{"/etc/a": {copy: "a.conf", scope: "system"}}`,
		`{"/usr/bin/a": {link: "/opt/a/bin"}}`,
		`{"/usr/bin/a": {download: {url: "https://x/a", sha256: "0000000000000000000000000000000000000000000000000000000000000000"}}}`,
		`{"/usr/bin/a": {download: {url: "https://x/a"}}}`,
	} {
		if err := accepted(file); err != nil {
			t.Errorf("%s: refused: %v", file, err)
		}
	}
	for _, file := range []string{
		`{"etc/a": {content: "x"}}`,
		`{"/etc/a": {}}`,
		`{"/etc/a": {content: "x", copy: "a"}}`,
		`{"/etc/a": {content: "x", scope: "root"}}`,
	} {
		if accepted(file) == nil {
			t.Errorf("%s: accepted", file)
		}
	}
}
