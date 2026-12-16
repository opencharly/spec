package schema_test

import (
	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"encoding/json"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
	"google.golang.org/protobuf/proto"
	"strings"
	"testing"
)

func TestBuildSignedActionWire(t *testing.T) {
	ctx := cuecontext.New()
	source, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	root := ctx.CompileString(source)
	if err := root.Err(); err != nil {
		t.Fatal(err)
	}
	in := root.LookupPath(cue.ParsePath("#BuildInput"))
	out := root.LookupPath(cue.ParsePath("#BuildOutput"))
	if !in.Exists() || !out.Exists() {
		t.Fatal("signed Build input or output missing")
	}
	digest := "sha256:" + strings.Repeat("a", 64)
	payload := `{"identity":"fixture.build","start":{"form":"image","digest":"` + digest + `"},"ir":[{"file":{"path":"/opt/fixture","content":"inert"}},{"command":{"command":"fixture","guard":{"creates":"/opt/fixture"}}}],"form":"image"}`
	cases := []struct {
		name, src string
		ok        bool
	}{
		{"ordered", payload, true},
		{"volume", strings.Replace(payload, `"form":"image"}`, `"form":"volume"}`, 1), true},
		{"missing guard", strings.Replace(payload, `,"guard":{"creates":"/opt/fixture"}`, "", 1), false},
		{"mutable parent", strings.Replace(payload, digest, "latest", 1), false},
		{"unknown form", strings.Replace(payload, `"form":"image"}`, `"form":"engine"}`, 1), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wire, err := proto.Marshal(&pb.BuildInput{Build: []byte(tc.src)})
			if err != nil {
				t.Fatal(err)
			}
			var request pb.BuildInput
			if err := proto.Unmarshal(wire, &request); err != nil {
				t.Fatal(err)
			}
			value := in.Unify(ctx.CompileBytes(request.GetBuild()))
			err = value.Validate(cue.Concrete(true))
			if (err == nil) != tc.ok {
				t.Fatalf("validation=%v", err)
			}
			if !tc.ok {
				return
			}
			var got spec.BuildInput
			if err := value.Decode(&got); err != nil {
				t.Fatal(err)
			}
			if string(got.Start.Digest) != digest || got.Start.Form != "image" {
				t.Fatalf("start identity lost: %+v", got.Start)
			}
			bytes, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var shape struct {
				Ir []map[string]any `json:"ir"`
			}
			if err := json.Unmarshal(bytes, &shape); err != nil {
				t.Fatal(err)
			}
			if len(shape.Ir) != 2 {
				t.Fatalf("IR length changed: %s", bytes)
			}
			file, fileOK := shape.Ir[0]["file"].(map[string]any)
			cmd, cmdOK := shape.Ir[1]["command"].(map[string]any)
			guard, guardOK := cmd["guard"].(map[string]any)
			if !fileOK || !cmdOK || !guardOK || file["path"] != "/opt/fixture" || file["content"] != "inert" || cmd["command"] != "fixture" || guard["creates"] != "/opt/fixture" {
				t.Fatalf("IR order or content changed: %s", bytes)
			}
		})
	}
	checkBuildReplyWire(t, ctx, out, digest)
}

func checkBuildReplyWire(t *testing.T, ctx *cue.Context, out cue.Value, digest string) {
	t.Helper()
	replyBytes, err := proto.Marshal(&pb.BuildOutput{Build: []byte(`{"artifact":{"form":"image","digest":"` + digest + `"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	var reply pb.BuildOutput
	if err := proto.Unmarshal(replyBytes, &reply); err != nil {
		t.Fatal(err)
	}
	value := out.Unify(ctx.CompileBytes(reply.GetBuild()))
	if err := value.Validate(cue.Concrete(true)); err != nil {
		t.Fatal(err)
	}
	var result spec.BuildOutput
	if err := value.Decode(&result); err != nil || result.Artifact.Form != "image" || string(result.Artifact.Digest) != digest {
		t.Fatalf("artifact result=%+v error=%v", result, err)
	}
	for _, bad := range []string{`{"artifact":{"form":"unknown","digest":"` + digest + `"}}`, `{"artifact":{"form":"image","digest":"latest"}}`} {
		if err := out.Unify(ctx.CompileString(bad)).Validate(cue.Concrete(true)); err == nil {
			t.Fatalf("accepted invalid Build reply: %s", bad)
		}
	}
}
