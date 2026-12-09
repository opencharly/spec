package proto_test

// deploy_traits_host_wire_test.go — the WIRE half of the D-NEST-7 trait: #DeployTraits.host must
// cross Describe, so the generated DeployTraits message carries it as a bytes carrier
// (`host_json`) and a trait's row survives Marshal/Unmarshal. The descriptor assertion
// additionally fails when the protocol schema drops the field and wire-gen regenerates without
// it, so the schema edit cannot silently shrink the message again.

import (
	"testing"

	"google.golang.org/protobuf/proto"

	specproto "github.com/opencharly/spec/proto"
)

func TestDeployTraitsCarriesTheHostRowOnTheWire(t *testing.T) {
	row := []byte(`{"device":{"kvm":{}, "vhost_net":{}}}`)
	traits := &specproto.DeployTraits{Venue: "ssh", MachineVenue: true, ExclusiveVenue: true, HostJson: row}

	wire, err := proto.Marshal(traits)
	if err != nil {
		t.Fatalf("marshal the traits with a host row: %v", err)
	}
	var back specproto.DeployTraits
	if err := proto.Unmarshal(wire, &back); err != nil {
		t.Fatalf("unmarshal the traits with a host row: %v", err)
	}
	if string(back.GetHostJson()) != string(row) {
		t.Fatalf("host row did not survive the wire: got %q, want %q", back.GetHostJson(), row)
	}

	md := traits.ProtoReflect().Descriptor()
	f := md.Fields().ByName("host_json")
	if f == nil {
		t.Fatalf("DeployTraits declares no host_json field; the D-NEST-7 host row cannot reach the host's trait snapshot")
	}
	if f.Number() != 11 {
		t.Fatalf("DeployTraits.host_json number = %d, want 11", f.Number())
	}
}
