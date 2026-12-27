package climodel

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestAPublicationCrossesTheWireAsItWas: what core writes for the `publication` store is what a plugin reads, also when
// the deployment publishes nothing (D-PUB-4).
func TestAPublicationCrossesTheWireAsItWas(t *testing.T) {
	for _, set := range []spec.PublicationSet{{}, {"web": "127.0.0.1:40123"}} {
		want := spec.StoreValueWire{Publication: &set}
		wire, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		var got spec.StoreValueWire
		if err := DecodeGeneratedJSON("#StoreValue", wire, &got); err != nil {
			t.Fatalf("%s: %v", wire, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("read %+v, wrote %+v", got.Publication, want.Publication)
		}
	}
}

// TestTheNumberOfRootCrossesTheWire: 0 is the number of `root`, and not the absence of one (D-VERB-11).
func TestTheNumberOfRootCrossesTheWire(t *testing.T) {
	zero := spec.AccountNumber(0)
	for def, check := range map[string]any{
		"#UserCheck":  &spec.UserCheck{Name: "root", Uid: &zero, Gid: &zero, Present: true},
		"#GroupCheck": &spec.GroupCheck{Name: "root", Gid: &zero, Present: true},
	} {
		wire, err := json.Marshal(check)
		if err != nil {
			t.Fatal(err)
		}
		got := reflect.New(reflect.TypeOf(check).Elem()).Interface()
		if err := DecodeGeneratedJSON(def, wire, got); err != nil {
			t.Fatalf("%s: %v", wire, err)
		}
		if !reflect.DeepEqual(got, check) {
			t.Errorf("%s: read %+v, wrote %s", def, got, wire)
		}
	}
}
