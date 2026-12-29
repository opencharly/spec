package climodel

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestAGrantReportCrossesTheWireAsItWas: what core writes for the `grant` store is what a plugin reads, also for an
// item that holds no host resource and so has no lease (D-VAL-31, D-HW-8).
func TestAGrantReportCrossesTheWireAsItWas(t *testing.T) {
	want := spec.StoreValueWire{Grant: &spec.GrantReport{
		Item: []spec.GrantReported{
			{Type: "cpu", Name: "core", Grant: spec.Opaque{}, Node: "web"},
			{Type: "gpu", Name: "nvidia", Grant: spec.Opaque{"device": "gpu0"}, Lease: &spec.Lease{Resource: "gpu0", Mode: "shared"}, Node: "web.db"},
		},
		Unbound: []spec.GrantNamed{{Type: "device", Name: "kvm", Node: "web"}},
		Unmet:   []spec.GrantNamed{},
	}}
	wire, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got spec.StoreValueWire
	if err := DecodeGeneratedJSON("#StoreValue", wire, &got); err != nil {
		t.Fatalf("%s: %v", wire, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, wrote %+v", got.Grant, want.Grant)
	}
}
