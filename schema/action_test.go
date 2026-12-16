package schema_test

import (
	"encoding/json"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

func TestSignedActionContract(t *testing.T) {
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	def := ctx.CompileString(source).LookupPath(cue.ParsePath("#Action"))
	if err := def.Err(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		input string
		arm   string
		scope string
	}{
		{"package", `{package:{name:"curl"}}`, "package", "system"},
		{"package locator", `{package:{name:"npm:fixture",config:{channel:"test"}}}`, "package", "system"},
		{"package repo", `{package_repo:{name:"example",url:"https://example.com/packages"}}`, "package_repo", "system"},
		{"file", `{file:{path:"/opt/fixture",content:"inert"}}`, "file", "system"},
		{"service", `{service:{name:"test-service",exec:"fixture-service"}}`, "service", "system"},
		{"user", `{user:{name:"fixture",uid:1001}}`, "user", "system"},
		{"env", `{env:{name:"FIXTURE_ENV",value:"test"},scope:"user"}`, "env", "user"},
		{"command", `{command:{command:"fixture-command",guard:{creates:"/opt/fixture"}}}`, "command", "system"},
		{"missing guard", `{command:{command:"fixture-command"}}`, "", ""},
		{"relative file", `{file:{path:"relative/fixture",content:"inert"}}`, "", ""},
		{"unknown scope", `{env:{name:"FIXTURE_ENV",value:"test"},scope:"host"}`, "", ""},
		{"multiple arms", `{user:{name:"fixture"},env:{name:"FIXTURE_ENV",value:"test"}}`, "", ""},
		{"unknown action", `{mount:{path:"/opt/fixture"}}`, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			value := def.Unify(ctx.CompileString(tc.input))
			err := value.Validate(cue.Concrete(true))
			if tc.arm == "" {
				if err == nil {
					t.Fatal("accepted input outside the signed action vocabulary")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var action spec.Action
			if err := value.Decode(&action); err != nil {
				t.Fatal(err)
			}
			if len(action) != 2 || action[tc.arm] == nil || action["scope"] != tc.scope {
				t.Fatalf("expected one %s action at %s scope, got %#v", tc.arm, tc.scope, action)
			}
			wire, err := json.Marshal(action)
			if err != nil {
				t.Fatal(err)
			}
			if err := def.Unify(ctx.CompileBytes(wire)).Validate(cue.Concrete(true)); err != nil {
				t.Fatalf("generated action's JSON did not round-trip against the signed schema: %v", err)
			}
		})
	}
}
