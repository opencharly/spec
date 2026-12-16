package schema_test

import (
	"encoding/json"
	"testing"

	"github.com/opencharly/spec/spec"
)

func TestRecordWireContract(t *testing.T) {
	for _, tc := range []struct {
		name, def, doc string
		carrier        any
		want           bool
	}{
		{"get", "#StoreKey", `{"record":"cursor"}`, &spec.StoreKeyWire{}, true},
		{"get reply empty", "#StoreValue", `{"record":{}}`, &spec.StoreValueWire{}, true},
		{"put empty", "#PutInput", `{"record":{},"key":"cursor"}`, &spec.PutInputWire{}, true},
		{"put fields", "#PutInput", `{"record":{"cursor":"a","count":1},"key":"hwm"}`, &spec.PutInputWire{}, true},
		{"get alternate store", "#StoreKey", `{"record":"cursor","config":{}}`, nil, false},
		{"get injected caller", "#StoreKey", `{"record":"cursor","caller":"other"}`, nil, false},
		{"get key object", "#StoreKey", `{"record":{"name":"cursor"}}`, nil, false},
		{"get path key", "#StoreKey", `{"record":"a/b"}`, nil, false},
		{"put without key", "#PutInput", `{"record":{}}`, nil, false},
		{"put null", "#PutInput", `{"record":null,"key":"cursor"}`, nil, false},
		{"put injected caller", "#PutInput", `{"record":{},"key":"cursor","caller":"other"}`, nil, false},
		{"put alternate arm", "#PutInput", `{"record":{},"key":"cursor","config":{}}`, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := unifyConcrete(t, tc.def, tc.doc)
			if (err == nil) != tc.want {
				t.Fatalf("CUE: %v; want acceptance %v", err, tc.want)
			}
			if !tc.want {
				return
			}
			if err := json.Unmarshal([]byte(tc.doc), tc.carrier); err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(tc.carrier)
			if err != nil {
				t.Fatal(err)
			}
			if err := unifyConcrete(t, tc.def, string(b)); err != nil {
				t.Fatalf("round trip: %s: %v", b, err)
			}
			var in, out map[string]json.RawMessage
			if err := json.Unmarshal([]byte(tc.doc), &in); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, &out); err != nil {
				t.Fatal(err)
			}
			if _, ok := out["record"]; !ok || len(in) != len(out) {
				t.Fatalf("record arm lost: %s", b)
			}
		})
	}
}
