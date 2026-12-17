package climodel

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestDecodeCheckInputJSON is the gate for the check row's CUE-first input decode:
// a valid #CheckInput (opaque config, a resolved venue — including a recursive SSH
// venue with an integer port — the optional run_as and the resolved check context of
// D-VERB-9) decodes into spec.CheckInput unchanged, and an input the contract rejects
// never reaches a handler.
func TestDecodeCheckInputJSON(t *testing.T) {
	cases := []struct {
		name, wire string
		ok         bool
	}{
		{"shell", `{"config":{"port":22,"listening":true},"venue":{"shell":{},"access":["exec"]},"phase":"deployment"}`, true},
		{"recursive_ssh_port_2222", `{"config":{"verb":"port"},"venue":{"container":{"driver":"bubblewrap","name":"room"},"access":["exec"],"via":{"ssh":{"host":"fixture.invalid","port":2222},"access":["exec"]}},"run_as":"arch","phase":"deployment"}`, true},
		{"context", `{"config":{},"venue":{"shell":{},"access":["exec"]},"phase":"artifact","os":["fedora-43","fedora"],"dial_timeout":"3s","endpoint":{"page":{"host":"127.0.0.1","port":8080,"transport":"tcp","protocol":"http","path":"/"}}}`, true},
		{"display_venue", `{"config":{},"venue":{"shell":{},"access":["exec","display"],"display":{"socket":"/run/vnc.sock","secret":"vmi-ticket"}},"phase":"deployment"}`, true},
		{"missing_venue", `{"config":{},"phase":"deployment"}`, false},
		{"missing_config", `{"venue":{"shell":{},"access":["exec"]},"phase":"deployment"}`, false},
		{"missing_phase", `{"config":{},"venue":{"shell":{},"access":["exec"]}}`, false},
		{"display_venue_missing_display", `{"config":{},"venue":{"shell":{},"access":["exec","display"]},"phase":"deployment"}`, false},
		{"endpoint_missing_host", `{"config":{},"venue":{"shell":{},"access":["exec"]},"phase":"deployment","endpoint":{"page":{"port":8080,"transport":"tcp"}}}`, false},
		{"fractional_port", `{"config":{},"venue":{"ssh":{"host":"fixture.invalid","port":22.5},"access":["exec"]},"phase":"deployment"}`, false},
		{"venue_missing_access", `{"config":{},"venue":{"shell":{}},"phase":"deployment"}`, false},
		{"old_flat_venue", `{"config":{},"venue":{"kind":"shell","access":["exec"]},"phase":"deployment"}`, false},
		{"unknown_field", `{"config":{},"venue":{"shell":{},"access":["exec"]},"phase":"deployment","extra":true}`, false},
		{"trailing_json", `{"config":{},"venue":{"shell":{},"access":["exec"]},"phase":"deployment"} {}`, false},
		{"null_root", `null`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeCheckInputJSON([]byte(tc.wire))
			if (err == nil) != tc.ok {
				t.Fatalf("expected accepted=%t: %v", tc.ok, err)
			}
			if !tc.ok {
				return
			}
			var want map[string]any
			if err := json.Unmarshal([]byte(tc.wire), &want); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var roundTrip map[string]any
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(roundTrip, want) {
				t.Fatalf("wire changed: got=%v want=%v", roundTrip, want)
			}
			if err := ValidateGenerated("#CheckInput", got); err != nil {
				t.Fatalf("Go carrier does not revalidate: %v", err)
			}
		})
	}
}
