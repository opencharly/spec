package schema_test

import (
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

// TestCreateFields holds the `create` fields core owns: a body of the kind is accepted, and a field of
// another kind is refused (D-DEP-1, D-DEP-7).
func TestCreateFields(t *testing.T) {
	root := compiled(t, "")
	if err := root.Err(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		def, body string
		ok        bool
	}{
		{"#MachineFields", `{from: "web-box", publish: http: port: 8080}`, true},
		{"#MachineFields", `{from: "web-box", mount: data: name: "store"}`, true},
		{"#MachineFields", `{from: "web-box", install_opt: verify: true}`, false},
		{"#MachineFields", `{publish: http: port: 8080}`, false},
		{"#AgentFields", `{from: "web-box"}`, true},
		{"#AgentFields", `{from: "web-box", publish: http: port: 8080}`, false},
	} {
		err := root.LookupPath(cue.ParsePath(c.def)).Unify(cuecontext.New().CompileString(c.body)).Validate(cue.Concrete(true))
		if (err == nil) != c.ok {
			t.Errorf("%s %s: accepted=%v, want %v: %v", c.def, c.body, err == nil, c.ok, err)
		}
	}
}

// TestDeploymentFields holds the fields every deployment shares: an ephemeral deployment names its time
// to live, no field picks a driver, and a word is snake_case (D-DEP-3, D-DRV-2, D-NAME-2).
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
		`{description: "a web server", update_gate: "restart_only"}`:          true,
		`{description: "a web server", update_gate: "restart-only"}`:          false,
		`{description: "a web server", driver: "podman"}`:                     false,
		`{disposable: true}`: false,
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
		`{create: {}}`: true,
		`{create: {}, connect: ["shell", "ssh", "kvm"], top: ["connect"], admit: ["candy", "kubernetes"], content: true, connect_create: true}`: true,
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
