package main

import (
	"encoding/json"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"google.golang.org/protobuf/proto"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

func callHeaderSchema(t *testing.T) (*cue.Context, cue.Value) {
	t.Helper()
	ctx := cuecontext.New()
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	schemaValue := ctx.CompileString(src + "\n#RolePatternProbe: close(_role)\n")
	if err := schemaValue.Err(); err != nil {
		t.Fatal(err)
	}
	return ctx, schemaValue
}

func terminalHeaderRoundTrip(t *testing.T, payload map[string]string) []byte {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := proto.Marshal(&pb.TerminalFrame{HeaderJson: raw, InputJson: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	var frame pb.TerminalFrame
	if err := proto.Unmarshal(wire, &frame); err != nil {
		t.Fatal(err)
	}
	return frame.GetHeaderJson()
}

func TestCallHeaderIsDeclaredAndGenerated(t *testing.T) {
	ctx, schemaValue := callHeaderSchema(t)
	def := schemaValue.LookupPath(cue.ParsePath("#CallHeader"))
	if !def.Exists() {
		t.Fatal("carrier header_json names a missing signed payload")
	}
	cases := []struct {
		name, field, value string
		omit, accept       bool
	}{
		{name: "signed", accept: true},
		{name: "host", field: "key", value: "host:core", accept: true},
		{name: "grace", field: "grace", value: "8s", accept: true},
		{name: "legacy role", field: "key", value: "command:hop"},
		{name: "a key names no parent", field: "key", value: "subcommand:hop:comment"},
		{name: "undeclared role", field: "key", value: "hostt:core"},
		{name: "short ID", field: "call_id", value: "a"},
		{name: "missing project", field: "project", omit: true},
		{name: "bad digest", field: "project", value: "sha256:abc"},
		{name: "fractional deadline", field: "deadline", value: "1.5s"},
		{name: "missing deadline", field: "deadline", omit: true},
		{name: "unitless grace", field: "grace", value: "8"},
		{name: "unknown field", field: "caller", value: "peer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := map[string]string{
				"call_id": strings.Repeat("a", 32), "key": "subcommand:hop",
				"project": "sha256:" + strings.Repeat("b", 64), "deadline": "60s",
			}
			if tc.omit {
				delete(payload, tc.field)
			} else if tc.field != "" {
				payload[tc.field] = tc.value
			}
			value := def.Unify(ctx.CompileBytes(terminalHeaderRoundTrip(t, payload)))
			err := value.Validate(cue.Concrete(true))
			if (err == nil) != tc.accept {
				t.Fatalf("signed header accepted=%t want %t: %v", err == nil, tc.accept, err)
			}
			if !tc.accept {
				return
			}
			wantGrace := payload["grace"]
			if wantGrace == "" {
				wantGrace = "10s"
			}
			want := spec.CallHeader{
				CallID: spec.CallId(payload["call_id"]), Key: spec.Key(payload["key"]),
				Project: spec.Digest(payload["project"]), Deadline: spec.CallDuration(payload["deadline"]),
				Grace: spec.CallDuration(wantGrace),
			}
			var got spec.CallHeader
			if err := value.Decode(&got); err != nil || got != want {
				t.Fatalf("generated header=%+v want %+v: %v", got, want, err)
			}
		})
	}
}

func TestCoreRoleIsNotAnAuthoredCapability(t *testing.T) {
	ctx, schemaValue := callHeaderSchema(t)
	for _, name := range []string{"#Need", "#Use", "#Provide"} {
		def := schemaValue.LookupPath(cue.ParsePath(name))
		if err := def.Unify(ctx.CompileString("{subcommand: {hop: {}}}")).Validate(cue.Concrete(true)); err != nil {
			t.Errorf("%s refused a plugin role: %v", name, err)
		}
		if err := def.Unify(ctx.CompileString("{host: {core: {}}}")).Validate(cue.Concrete(true)); err == nil {
			t.Errorf("%s accepted the core-only role", name)
		}
	}
}

func TestRoleKeyPatternRefusesInvalidWord(t *testing.T) {
	ctx, schemaValue := callHeaderSchema(t)
	// Close the table in the instrument so an unmatched pattern cannot be ignored.
	def := schemaValue.LookupPath(cue.ParsePath("#RolePatternProbe"))
	if err := def.Unify(ctx.CompileString("{kind: {core: false}}")).Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("valid role: %v", err)
	}
	if err := def.Unify(ctx.CompileString(`{"invalid-role!": {core: false}}`)).Validate(cue.Concrete(true)); err == nil {
		t.Fatal("role vocabulary constraint admitted a label outside #Word")
	}
}
