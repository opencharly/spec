package schema_test

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// compiled is the shipped schema with body appended.
func compiled(t *testing.T, body string) cue.Value {
	t.Helper()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	return cuecontext.New().CompileString(source + body)
}

// TestDeploymentKindRowsCreateTheirBodies holds each row's `create` fields: a body its kind writes is
// accepted, and a field of another kind is refused (D-DEP-1, D-DEP-6).
func TestDeploymentKindRowsCreateTheirBodies(t *testing.T) {
	root := compiled(t, "\n#TestCreate: {for k, r in _deploymentKind {(k): r.create}}\n")
	if err := root.Err(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kind, body string
		ok         bool
	}{
		{"pod", `{from: "web-box", publish: http: port: 8080}`, true},
		{"pod", `{from: "web-box", install_opt: verify: true}`, false},
		{"pod", `{publish: http: port: 8080}`, false},
		{"vm", `{from: "web-box", mount: data: name: "store"}`, true},
		{"vm", `{from: "web-box", node: a: {}}`, false},
		{"kubernetes", `{node: a: control_plane: true, storage: name: "standard"}`, true},
		{"kubernetes", `{publish: http: port: 8080}`, false},
		{"local", `{install_opt: verify: true, env: A: "b"}`, true},
		{"local", `{from: "web-box"}`, false},
		{"agent", `{from: "web-box"}`, true},
		{"agent", `{from: "web-box", publish: http: port: 8080}`, false},
		{"volume", `{pull: [{source: "data-source"}]}`, true},
		{"volume", `{from: "web-box", publish: http: port: 8080}`, false},
	} {
		row := root.LookupPath(cue.ParsePath("#TestCreate." + c.kind))
		if !row.Exists() {
			t.Fatalf("no row %s", c.kind)
		}
		err := row.Unify(cuecontext.New().CompileString(c.body)).Validate(cue.Concrete(true))
		if (err == nil) != c.ok {
			t.Errorf("%s %s: accepted=%v, want %v: %v", c.kind, c.body, err == nil, c.ok, err)
		}
	}
}

// TestDeploymentFields holds the fields every deployment shares: an ephemeral deployment names its time
// to live, and no field picks a driver (D-DEP-3, D-DRV-2).
func TestDeploymentFields(t *testing.T) {
	root := compiled(t, "")
	if err := root.Err(); err != nil {
		t.Fatal(err)
	}
	fields := root.LookupPath(cue.ParsePath("#DeploymentFields"))
	for body, ok := range map[string]bool{
		`{description: "a web server"}`:                                       true,
		`{description: "a web server", ephemeral: ttl: "5m", concurrency: 2}`: true,
		`{description: "a web server", ephemeral: true}`:                      false,
		`{description: "a web server", ephemeral: {}}`:                        false,
		`{description: "a web server", resume: "never"}`:                      false,
		`{description: "a web server", driver: "podman"}`:                     false,
		`{disposable: true}`:                                                  false,
	} {
		err := fields.Unify(cuecontext.New().CompileString(body)).Validate(cue.Concrete(true))
		if (err == nil) != ok {
			t.Errorf("%s: accepted=%v, want %v: %v", body, err == nil, ok, err)
		}
	}
}

// TestDeploymentKindRowIsClosed: a row placed by an unknown word, reached through an unknown venue or
// carrying an undeclared column does not compile, and a row that states none of them does (D-NEST-2).
func TestDeploymentKindRowIsClosed(t *testing.T) {
	for row, ok := range map[string]bool{
		`{create: {}}`:                      true,
		`{create: {}, top: ["floating"]}`:   false,
		`{create: {}, connect: ["telnet"]}`: false,
		`{create: {}, inside: ["pod"]}`:     false,
		`{top: ["create"]}`:                 false,
	} {
		err := compiled(t, "\n#TestRow: #DeploymentKindRow & "+row+"\n").LookupPath(cue.ParsePath("#TestRow")).Validate(cue.Concrete(true))
		if (err == nil) != ok {
			t.Errorf("%s: accepted=%v, want %v: %v", row, err == nil, ok, err)
		}
	}
}

// TestADeploymentKindIsAReservedName: every word of the table is refused as a top-level node name
// (D-SCH-6).
func TestADeploymentKindIsAReservedName(t *testing.T) {
	root := compiled(t, "\n#TestKinds: _deploymentKindWord\n")
	var words []string
	if err := root.LookupPath(cue.ParsePath("#TestKinds")).Decode(&words); err != nil || len(words) == 0 {
		t.Fatalf("words = %v, %v", words, err)
	}
	name := root.LookupPath(cue.ParsePath("#TopName"))
	for _, w := range words {
		if err := name.Unify(cuecontext.New().CompileString(`"` + w + `"`)).Validate(cue.Concrete(true)); err == nil || !strings.Contains(err.Error(), "#TopName") {
			t.Errorf("%s is accepted as a node name: %v", w, err)
		}
	}
}
