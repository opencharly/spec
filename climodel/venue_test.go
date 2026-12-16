package climodel

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDecodeVenueOutputJSON(t *testing.T) {
	cases := []struct {
		name, wire string
		ok         bool
	}{
		{"container", `{"container":{"driver":"bubblewrap","name":"room"},"access":["exec","log","console"]}`, true},
		{"ssh", `{"ssh":{"host":"fixture.invalid","option":{"ServerAliveInterval":"30"}},"access":["exec"]}`, true},
		{"ssh_port", `{"ssh":{"host":"fixture.invalid","port":2222},"access":["exec"]}`, true},
		{"ssh_fractional_port", `{"ssh":{"host":"fixture.invalid","port":22.5},"access":["exec"]}`, false},
		{"shell", `{"shell":{},"access":["copy"]}`, true},
		{"kvm", `{"kvm":{"address":"fixture.invalid:5900"},"access":["console"]}`, true},
		{"kube", `{"kube":{"context":"fixture"},"access":["log"]}`, true},
		{"script", `{"script":{},"access":[]}`, true},
		{"recursive", `{"container":{"driver":"bubblewrap","name":"room"},"access":["exec"],"via":{"ssh":{"host":"fixture.invalid"},"access":["exec"],"via":{"shell":{},"access":["exec"]}}}`, true},
		{"no_access", `{"shell":{}}`, false},
		{"duplicate_access", `{"shell":{},"access":["exec","exec"]}`, false},
		{"unknown_access", `{"shell":{},"access":["unlisted"]}`, false},
		{"multiple_arms", `{"shell":{},"script":{},"access":["exec"]}`, false},
		{"legacy_kind", `{"kind":"shell","access":["exec"]}`, false},
		{"raw_ssh_args", `{"ssh":{"host":"fixture.invalid","args":["-v"]},"access":["exec"]}`, false},
		{"bad_ssh_option", `{"ssh":{"host":"fixture.invalid","option":{"lowercase":"1"}},"access":["exec"]}`, false},
		{"wrong_driver", `{"container":{"driver":"qemu","name":"room"},"access":["exec"]}`, false},
		{"trailing_json", `{"shell":{},"access":["exec"]} {}`, false},
		{"null_root", `null`, false},
		{"bad_via", `{"shell":{},"access":["exec"],"via":{"shell":{}}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeVenueOutputJSON([]byte(tc.wire))
			t.Logf("accepted=%t", err == nil)
			if (err == nil) != tc.ok {
				t.Fatalf("expected accepted=%t: %v", tc.ok, err)
			}
			if tc.ok {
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
				if err := ValidateGenerated("#VenueOutput", got); err != nil {
					t.Fatalf("Go carrier does not revalidate: %v", err)
				}
			}
		})
	}
}
