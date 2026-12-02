package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// A `vm:` node's body is a #Deploy (charly's node form: `<name>: {vm: {<#Deploy fields>}}`), and
// `provide` is one of its fields — DESIGN.cue's #DeploymentFields (D-CAP-3), beside `publish`
// (D-PUB-1). So a vm deployment declares a guest endpoint and publishes it by name in its own
// body, and the shipped schema accepts exactly that; an undeclared field stays refused.
func TestDeployBodyProvidesAndPublishesAnEndpoint(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	deploy := v.LookupPath(cue.ParsePath("#Deploy"))
	check := func(lit string) error {
		u := deploy.Unify(ctx.CompileString(lit))
		if u.Err() != nil {
			return u.Err()
		}
		return u.Validate(cue.Concrete(false))
	}
	vmBody := `from: "k3s-vm", provide: {endpoint: {"k8s-api": {port: 6443, transport: "tcp", protocol: "http"}}}, publish: {"k8s-api": {port: "auto"}}`
	if err := check(vmBody); err != nil {
		t.Fatalf("a vm body that provides and publishes an endpoint was rejected: %v", err)
	}
	if err := check(`from: "k3s-vm", endpoint: {"k8s-api": {port: 6443}}`); err == nil {
		t.Fatal("a bare `endpoint:` on the body (not under provide) must stay refused")
	}
}
