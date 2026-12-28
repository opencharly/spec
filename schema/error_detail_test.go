package schema_test

import (
	"encoding/json"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestAnAbsentRedactionIsAbsentOnTheWire: a detail without a marker has no `value` key, and a marker
// holds nothing but itself (D-SEC-1).
func TestAnAbsentRedactionIsAbsentOnTheWire(t *testing.T) {
	t.Run("no marker -> no `value` key at all", func(t *testing.T) {
		raw, err := json.Marshal(spec.ErrorDetail{Code: "reason", Text: "the target is not disposable"})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if v, ok := got["value"]; ok {
			t.Fatalf("an absent marker serialized as `value: %v` — `?` was lost (this is what the pointer fixes)", v)
		}
	})

	t.Run("a marker -> exactly {\"redacted\": true}", func(t *testing.T) {
		raw, err := json.Marshal(spec.ErrorDetail{Code: "ref", Text: "…", Value: &spec.Redacted{Redacted: true}})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		m, ok := got["value"].(map[string]any)
		if !ok {
			t.Fatalf("value = %v, want an object", got["value"])
		}
		if len(m) != 1 || m["redacted"] != true {
			t.Fatalf("value = %v, want exactly {\"redacted\": true}", m)
		}
	})
}
