package proto_test

// The payloads of `bind` and `unbind` make a round trip through the generated stubs, and the shipped schema
// judges what arrives (D-CAP-4).

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"google.golang.org/protobuf/proto"

	"github.com/opencharly/spec/internal/schematest"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// goodBindInput is a need of an `env`, what the providing node wrote, and the deployment that has the need.
func goodBindInput() spec.BindInput {
	return spec.BindInput{
		Need:       spec.BindNeed{Type: "env", Name: "API_URL", Config: spec.Opaque{}},
		Provide:    &spec.BindProvide{Node: "server", Config: spec.Opaque{"value": "http://server"}},
		Deployment: "bed",
	}
}

// validateAgainst validates a JSON payload against a shipped CUE definition — the check a type
// owner performs when the payload arrives.
func validateAgainst(t *testing.T, def string, raw []byte) error {
	t.Helper()
	v := schematest.Shipped(t).LookupPath(cue.ParsePath(def))
	if !v.Exists() {
		t.Fatalf("%s does not resolve in the shipped schema", def)
	}
	probe := cuecontext.New().CompileString(string(raw))
	if probe.Err() != nil {
		return probe.Err()
	}
	return v.Unify(probe).Validate(cue.Concrete(true))
}

// carry puts a JSON payload into a message's bytes field, marshals the message, unmarshals it, and
// returns the bytes field the far side would read — the whole wire path, no server needed.
func carry(t *testing.T, raw []byte, build func([]byte) proto.Message, field func(proto.Message) []byte) []byte {
	t.Helper()
	wire, err := proto.Marshal(build(raw))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	back := build(nil)
	if err := proto.Unmarshal(wire, back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got := field(back); !bytes.Equal(got, raw) {
		t.Fatalf("the bytes did not survive transport: %q", got)
	}
	return field(back)
}

// decodeAs is the far side's decode: the JSON payload back into the CUE-generated shape.
func decodeAs[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

// TestBindRoundTripsTheMergedShapes is the positive half: every field survives the wire, and the
// payload still validates against the shipped schema on the far side.
func TestBindRoundTripsTheMergedShapes(t *testing.T) {
	t.Run("BindInput: need, provide, deployment", func(t *testing.T) {
		in := goodBindInput()
		raw := mustJSON(t, in)
		got := decodeAs[spec.BindInput](t, carry(t, raw,
			func(b []byte) proto.Message { return &pb.BindInput{Bind: b} },
			func(m proto.Message) []byte { return m.(*pb.BindInput).GetBind() }))
		if got.Need.Type != in.Need.Type || got.Need.Name != in.Need.Name {
			t.Fatalf("need did not survive: got %+v, want %+v", got.Need, in.Need)
		}
		if got.Provide == nil || got.Provide.Node != in.Provide.Node || got.Provide.Config["value"] != "http://server" {
			t.Fatalf("the provide did not survive: got %+v, want %+v", got.Provide, in.Provide)
		}
		if got.Deployment != in.Deployment {
			t.Fatalf("deployment did not survive: %q, want %q", got.Deployment, in.Deployment)
		}
		if err := validateAgainst(t, "#BindInput", raw); err != nil {
			t.Fatalf("the round-tripped payload no longer validates against #BindInput: %v", err)
		}
	})

	t.Run("BindOutput: the binding", func(t *testing.T) {
		raw := mustJSON(t, spec.BindOutput{Binding: goodBinding()})
		got := decodeAs[spec.BindOutput](t, carry(t, raw,
			func(b []byte) proto.Message { return &pb.BindOutput{Bind: b} },
			func(m proto.Message) []byte { return m.(*pb.BindOutput).GetBind() }))
		if !reflect.DeepEqual(got.Binding, goodBinding()) {
			t.Fatalf("the binding did not survive: %+v", got.Binding)
		}
		if err := validateAgainst(t, "#BindOutput", raw); err != nil {
			t.Fatalf("the round-tripped binding no longer validates against #BindOutput: %v", err)
		}
	})

	t.Run("UnbindInput: the recorded binding and its deployment", func(t *testing.T) {
		in := spec.UnbindInput{Binding: goodBinding(), Deployment: "bed"}
		raw := mustJSON(t, in)
		got := decodeAs[spec.UnbindInput](t, carry(t, raw,
			func(b []byte) proto.Message { return &pb.UnbindInput{Unbind: b} },
			func(m proto.Message) []byte { return m.(*pb.UnbindInput).GetUnbind() }))
		if !reflect.DeepEqual(got, in) {
			t.Fatalf("the unbind input did not survive: got %+v, want %+v", got, in)
		}
		if err := validateAgainst(t, "#UnbindInput", raw); err != nil {
			t.Fatalf("the round-tripped unbind input no longer validates against #UnbindInput: %v", err)
		}
	})
}

// goodBinding is a binding as a type's owner returns it: what the type carries under its word, and the name.
func goodBinding() spec.Binding {
	return spec.Binding{"env": map[string]any{"value": "http://server"}, "name": "API_URL"}
}

// TestABindingIsOneOfItsType: `bind` returns, and `unbind` receives, one binding of a type that is bound at
// realize; `unbind` also receives the deployment.
func TestABindingIsOneOfItsType(t *testing.T) {
	for binding, valid := range map[string]bool{
		`{"env":{"value":"x"},"name":"A"}`:             true,
		`{"secret":{},"name":"token"}`:                 true,
		`{"network":{},"name":"house"}`:                true,
		`{"env":{"value":"x"}}`:                        false,
		`{"env":{},"name":"A"}`:                        false,
		`{"secret":{"value":"x"},"name":"token"}`:      false,
		`{"env":{"value":"x"},"secret":{},"name":"A"}`: false,
		`{"gpu":{},"name":"nvidia"}`:                   false,
		`{"path":"/run/secrets/token"}`:                false,
	} {
		for def, raw := range map[string]string{
			"#BindOutput":  `{"binding":` + binding + `}`,
			"#UnbindInput": `{"binding":` + binding + `,"deployment":"bed"}`,
		} {
			if err := validateAgainst(t, def, []byte(raw)); (err == nil) != valid {
				t.Errorf("%s %s: error %v, want valid=%v", def, raw, err, valid)
			}
		}
	}
	if err := validateAgainst(t, "#UnbindInput", []byte(`{"binding":{"secret":{},"name":"token"}}`)); err == nil {
		t.Error("#UnbindInput accepts a binding without its deployment")
	}
}

// TestBindInputIsValidatedAtTheBoundary: the wire carries every payload, and the schema refuses a malformed
// one, such as half a provide.
func TestBindInputIsValidatedAtTheBoundary(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"a need type outside #Word", `{"need":{"type":"Not A Word","name":"x","config":{}},"deployment":"bed"}`},
		{"a provide whose node is no #Ref", `{"need":{"type":"env","name":"X","config":{}},"provide":{"node":"The Server","config":{}},"deployment":"bed"}`},
		{"a provide without what the node wrote", `{"need":{"type":"env","name":"X","config":{}},"provide":{"node":"server"},"deployment":"bed"}`},
		{"a provide without its node", `{"need":{"type":"env","name":"X","config":{}},"provide":{"config":{}},"deployment":"bed"}`},
		{"no deployment", `{"need":{"type":"env","name":"X","config":{}}}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The bytes travel fine — the rejection is the schema's, not the transport's.
			wire, err := proto.Marshal(&pb.BindInput{Bind: []byte(c.raw)})
			if err != nil {
				t.Fatalf("marshal BindRequest: %v", err)
			}
			var back pb.BindInput
			if err := proto.Unmarshal(wire, &back); err != nil {
				t.Fatalf("unmarshal BindRequest: %v", err)
			}
			if got := string(back.GetBind()); got != c.raw {
				t.Fatalf("the bytes did not survive transport: %q", got)
			}
			if err := validateAgainst(t, "#BindInput", back.GetBind()); err == nil {
				t.Fatal("the boundary accepted a #BindInput the schema refuses — the payload is transported, not validated")
			}
		})
	}
	// And the positive control, so a validate-always-fails helper cannot pass this test.
	if err := validateAgainst(t, "#BindInput", mustJSON(t, goodBindInput())); err != nil {
		t.Fatalf("a well-formed #BindInput must validate: %v", err)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

// TestABindingNeedsNoProvider: a use bound to its default and a secret have no `provide` (D-CAP-4), and the
// key stays out of what is written.
func TestABindingNeedsNoProvider(t *testing.T) {
	in := goodBindInput()
	in.Provide = nil
	in.Need.Config = spec.Opaque{"default": "http://localhost"}
	raw := mustJSON(t, in)
	if bytes.Contains(raw, []byte("provide")) {
		t.Errorf("an absent provide is written: %s", raw)
	}
	if err := validateAgainst(t, "#BindInput", raw); err != nil {
		t.Errorf("a binding without a provider is refused: %v", err)
	}
}
