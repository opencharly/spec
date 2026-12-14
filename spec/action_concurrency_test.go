package spec

import (
	"encoding/json"
	"testing"

	"go.yaml.in/yaml/v4"
)

// D-STORE-15: a build section's action_concurrency is a count, `auto`, or absent (the build plugin's
// own default). It shares PublicationPort's one number-or-auto decoder, with no port ceiling.
func TestActionConcurrency_Forms(t *testing.T) {
	var s BuildSection
	if err := yaml.Unmarshal([]byte("action_concurrency: auto\n"), &s); err != nil || s.ActionConcurrency == nil || !s.ActionConcurrency.Auto {
		t.Fatalf("auto: got %+v %v", s.ActionConcurrency, err)
	}
	if err := yaml.Unmarshal([]byte("action_concurrency: 70000\n"), &s); err != nil || s.ActionConcurrency.Count != 70000 || s.ActionConcurrency.Auto {
		t.Fatalf("70000 (no port ceiling): got %+v %v", s.ActionConcurrency, err)
	}
	var absent BuildSection
	if err := yaml.Unmarshal([]byte("concurrency: 2\n"), &absent); err != nil || absent.ActionConcurrency != nil {
		t.Fatalf("absent must stay nil: got %+v %v", absent.ActionConcurrency, err)
	}
	for _, bad := range []string{"action_concurrency: 0\n", "action_concurrency: many\n", "action_concurrency: [2]\n"} {
		var x BuildSection
		if err := yaml.Unmarshal([]byte(bad), &x); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
	for _, c := range []struct {
		v    ActionConcurrency
		want string
	}{{ActionConcurrency{Auto: true}, `"auto"`}, {ActionConcurrency{Count: 3}, `3`}} {
		b, err := json.Marshal(c.v)
		if err != nil || string(b) != c.want {
			t.Errorf("marshal %+v = %s %v, want %s", c.v, b, err, c.want)
		}
		var back ActionConcurrency
		if err := json.Unmarshal(b, &back); err != nil || back != c.v {
			t.Errorf("round trip %+v: got %+v %v", c.v, back, err)
		}
	}
}
