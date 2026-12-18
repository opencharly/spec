package schema_test

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// TestDeploymentKindShapes holds the thirteen lifecycle shapes a deployment kind answers to
// DESIGN.cue's field sets: each definition admits a contract-shaped body and refuses one the
// contract refuses (a state no transition targets, a missing required field, a word outside a
// closed set).
func TestDeploymentKindShapes(t *testing.T) {
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	root := ctx.CompileString(source)
	if err := root.Err(); err != nil {
		t.Fatal(err)
	}
	digest := "sha256:" + strings.Repeat("a", 64)
	node := `"identity":"web","body":{},"reference":{}`
	cases := []struct {
		def, body string
		ok        bool
	}{
		{"#RealizeInput", `{` + node + `}`, true},
		{"#RealizeInput", `{` + node + `,"artifact":{"form":"image","digest":"` + digest + `"}}`, true},
		{"#RealizeInput", `{"identity":"web"}`, false},
		{"#RealizeOutput", `{"venue":{"container":{"driver":"podman","name":"web"},"access":["exec","log"]}}`, true},
		{"#RealizeOutput", `{}`, false},
		{"#TransitionInput", `{` + node + `,"to":"stopped"}`, true},
		{"#TransitionInput", `{` + node + `,"to":"absent"}`, true},
		{"#TransitionInput", `{` + node + `,"to":"paused"}`, false},
		{"#TransitionInput", `{` + node + `}`, false},
		{"#StatusOutput", `{"state":"running"}`, true},
		{"#StatusOutput", `{"state":"paused","revision":"` + digest + `","message":"asking"}`, true},
		{"#StatusOutput", `{"state":"gone"}`, false},
		{"#AdmitInput", `{` + node + `}`, true},
		{"#AdmitOutput", `{"revision":"` + digest + `","diagnostic":[]}`, true},
		{"#AdmitOutput", `{"diagnostic":[]}`, false},
		{"#ActivateInput", `{"identity":"web","revision":"` + digest + `"}`, true},
		{"#ActivateInput", `{"identity":"web"}`, false},
		{"#LogInput", `{` + node + `}`, true},
		{"#LogInput", `{` + node + `,"follow":true}`, true},
		{"#CaptureInput", `{` + node + `}`, true},
		{"#CaptureInput", `{` + node + `,"capture":"process"}`, true},
		{"#CaptureInput", `{` + node + `,"capture":"memory"}`, false},
		{"#CaptureOutput", `{"artifact":{"form":"image","digest":"` + digest + `"}}`, true},
		{"#CaptureOutput", `{}`, false},
		{"#RestoreInput", `{` + node + `,"artifact":{"form":"image","digest":"` + digest + `"}}`, true},
		{"#RestoreInput", `{` + node + `}`, false},
		{"#GrantInput", `{` + node + `}`, true},
		{"#GrantOutput", `{"item":[{"need":"gpu","grant":{"device":"nvidia.com/gpu=0"},"lease":{"resource":"gpu0","mode":"exclusive"}}]}`, true},
		{"#GrantOutput", `{"item":[{"need":"gpu","grant":{},"lease":{"resource":"gpu0","mode":"forever"}}]}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.def+"/"+tc.body, func(t *testing.T) {
			def := root.LookupPath(cue.ParsePath(tc.def))
			if !def.Exists() {
				t.Fatalf("%s is not declared by the schema package", tc.def)
			}
			err := def.Unify(ctx.CompileString(tc.body)).Validate(cue.Concrete(true))
			if tc.ok && err != nil {
				t.Fatalf("%s refused a contract-shaped body: %v", tc.def, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf("%s admitted a body the contract refuses: %s", tc.def, tc.body)
			}
		})
	}
}
