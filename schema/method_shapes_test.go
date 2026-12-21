package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// The method shapes refuse what DESIGN.cue refuses: a missing required field, a field the shape does
// not have, and a binding of a type that binds nothing.
func TestMethodShapesAreClosed(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(src)
	if v.Err() != nil {
		t.Fatal(v.Err())
	}
	check := func(def, body string) error {
		return v.LookupPath(cue.ParsePath(def)).Unify(ctx.CompileString(body)).Validate(cue.Concrete(true))
	}
	const id, node = `identity: "pod.web"`, `identity: "pod.web", reference: {}`
	for _, c := range []struct{ def, good, bad string }{
		{"#RealizeInput", `{` + node + `, body: {}, binding: []}`, `{` + node + `, body: {}}`},
		{"#AdmitInput", `{` + node + `, body: {}, binding: [{secret: {}, name: "key"}]}`, `{` + node + `, body: {}, binding: [{driver_api: {}, name: "x"}]}`},
		{"#Event", `{call_id: "0123456789abcdef0123456789abcdef", activity: "build", message: "m", progress: 0.5}`, `{call_id: "0123456789abcdef0123456789abcdef", activity: "build", message: "m", progress: 2}`},
		{"#ExecInput", `{` + id + `, command: ["true"]}`, `{` + id + `}`},
		{"#ExecInput", `{command: ["true"]}`, `{command: ["true"], venue: "host"}`},
		{"#ForwardInput", `{port: 8443}`, `{host: "127.0.0.1"}`},
		{"#ForwardInput", `{` + id + `, host: "10.0.0.4", port: 1}`, `{` + id + `, port: 0}`},
		{"#ForwardOutput", `{address: "127.0.0.1:41235"}`, `{address: "127.0.0.1"}`},
		{"#ProjectInput", `{` + id + `}`, `{` + id + `, extra: 1}`},
		{"#CallInput", `{request: {}}`, `{}`},
		{"#ValidateOutput", `{diagnostic: []}`, `{diagnostic: [], extra: 1}`},
	} {
		if err := check(c.def, c.good); err != nil {
			t.Errorf("%s refused %s: %v", c.def, c.good, err)
		}
		if err := check(c.def, c.bad); err == nil {
			t.Errorf("%s accepted %s", c.def, c.bad)
		}
	}
}
