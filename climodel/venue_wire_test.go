package climodel

import (
	"bytes"
	"encoding/json"
	"testing"

	pb "github.com/opencharly/spec/proto"
	"google.golang.org/protobuf/proto"
)

func TestVenueOutputMethodCarrier(t *testing.T) {
	method := pb.File_plugin_proto.Services().ByName("Charly").Methods().ByName("venue")
	if method == nil || method.Output().FullName() != "charlyplugin.VenueOutput" {
		t.Fatal("the released venue row does not carry VenueOutput")
	}
	for _, p := range []struct {
		name, wire string
		accept     bool
	}{
		{"recursive", `{"shell":{},"access":["copy"],"via":{"ssh":{"host":"fixture.invalid","port":2222},"access":["exec"]}}`, true},
		{"flat", `{"kind":"shell","access":["exec"]}`, false},
		{"missing access", `{"shell":{}}`, false},
		{"fractional port", `{"ssh":{"host":"fixture.invalid","port":22.5},"access":["exec"]}`, false},
	} {
		t.Run(p.name, func(t *testing.T) {
			wire, e := proto.Marshal(&pb.VenueOutput{Venue: []byte(p.wire), CallId: "probe"})
			if e != nil {
				t.Fatal(e)
			}
			var frame pb.VenueOutput
			if e = proto.Unmarshal(wire, &frame); e != nil {
				t.Fatal(e)
			}
			if frame.GetCallId() != "probe" {
				t.Fatal("carrier lost correlation")
			}
			out, e := DecodeVenueOutputJSON(frame.GetVenue())
			if (e == nil) != p.accept {
				t.Fatalf("accepted=%v wanted %v: %v", e == nil, p.accept, e)
			}
			if !p.accept {
				return
			}
			outJSON, e := json.Marshal(out)
			if e != nil || !bytes.Contains(outJSON, []byte(`"port":2222`)) {
				t.Fatalf("nested port lost: %s (%v)", outJSON, e)
			}
		})
	}
}
