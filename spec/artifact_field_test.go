package spec

import (
	"encoding/json"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/internal/schematest"
)

// TestAnArtifactGoesThroughItsGoType: each message with an artifact satisfies its definition when Go writes it, keeps the
// artifact when Go reads it, and has none where the definition lets it go and nobody set it.
func TestAnArtifactGoesThroughItsGoType(t *testing.T) {
	artifact := WireArtifactRef{Form: "image", Digest: Digest("sha256:" + strings.Repeat("a", 64))}
	identity, body, reference := Ref("web"), Opaque{}, map[string]Resolved{}
	for _, c := range []struct {
		definition string
		message    any
		has        bool
	}{
		{"#CaptureOutput", &CaptureOutput{Artifact: artifact}, true},
		{"#RestoreInput", &RestoreInput{Identity: identity, Body: body, Reference: reference, Artifact: artifact}, true},
		{"#RealizeInput", &RealizeInput{Identity: identity, Body: body, Reference: reference, Binding: []Binding{}, Artifact: artifact}, true},
		{"#RealizeInput", &RealizeInput{Identity: identity, Body: body, Reference: reference, Binding: []Binding{}}, false},
		{"#AdmitInput", &AdmitInput{Identity: identity, Body: body, Reference: reference, Binding: []Binding{}, Artifact: artifact}, true},
		{"#AdmitInput", &AdmitInput{Identity: identity, Body: body, Reference: reference, Binding: []Binding{}}, false},
	} {
		data, err := json.Marshal(c.message)
		if err != nil {
			t.Fatal(err)
		}
		definition := schematest.Shipped(t).LookupPath(cue.ParsePath(c.definition))
		if err := definition.Unify(cuecontext.New().CompileBytes(data)).Validate(cue.Concrete(true)); err != nil {
			t.Errorf("%s: %s: %v", c.definition, data, err)
		}
		var sent struct {
			Artifact *WireArtifactRef `json:"artifact"`
		}
		if err := json.Unmarshal(data, &sent); err != nil {
			t.Fatal(err)
		}
		if there := sent.Artifact != nil; there != c.has || there && *sent.Artifact != artifact {
			t.Errorf("%s: %s", c.definition, data)
		}
	}
}

// TestAnEmptyStructIsSentWhereItSaysSomething: where an optional struct says something by being there, one that is set and
// empty is sent, and one that nobody set is not.
func TestAnEmptyStructIsSentWhereItSaysSomething(t *testing.T) {
	for _, c := range []struct {
		field      string
		set, unset any
	}{
		{"agent", Skill{Agent: &SkillAgent{}}, Skill{}},
		{"agent", LabelSkillSpec{Agent: &SkillAgent{}}, LabelSkillSpec{}},
		{"boot", Os{Boot: &Boot{}}, Os{}},
		{"retry", StageAlt{Retry: &Retry{}}, StageAlt{}},
		{"observed", StepVerdict{Observed: &CheckOutput{}}, StepVerdict{}},
		{"requires_approval", WorkflowRunReply{RequiresApproval: &WorkflowApproval{}}, WorkflowRunReply{}},
	} {
		for message, want := range map[any]bool{&c.set: true, &c.unset: false} {
			data, err := json.Marshal(message)
			if err != nil {
				t.Fatal(err)
			}
			var sent map[string]json.RawMessage
			if err := json.Unmarshal(data, &sent); err != nil {
				t.Fatal(err)
			}
			if value, there := sent[c.field]; there != want || there && string(value) != "{}" {
				t.Errorf("%T: %s", c.set, data)
			}
		}
	}
}

// TestASourceWithoutAChecksumSatisfiesItsDefinition: a source of a vm that has no checksum has none in its message.
func TestASourceWithoutAChecksumSatisfiesItsDefinition(t *testing.T) {
	for _, source := range []VmSource{{Kind: "bootc", Box: "web"}, {Kind: "imported", LibvirtName: "x", DiskPath: "/a", DiskFormat: "qcow2"}} {
		data, err := json.Marshal(source)
		if err != nil {
			t.Fatal(err)
		}
		definition := schematest.Shipped(t).LookupPath(cue.ParsePath("#VmSource"))
		if err := definition.Unify(cuecontext.New().CompileBytes(data)).Validate(cue.Concrete(true)); err != nil {
			t.Errorf("%s: %v", data, err)
		}
	}
}
