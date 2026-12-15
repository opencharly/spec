package spec_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/opencharly/spec/climodel"
	"github.com/opencharly/spec/spec"
	"go.yaml.in/yaml/v4"
)

func TestCandyPluginModuleContract(t *testing.T) {
	for _, tc := range []struct {
		name, document, rejected string
	}{
		{"canonical plugin", `{"description":"Native HOP","module":"github.com/opencharly/plugin-hop","provide":{"subcommand":{"hop":{}}}}`, ""},
		{"ordinary candy", `{"description":"Ordinary candy"}`, ""},
		{"malformed module", `{"description":"Invalid","module":"not a Go module","provide":{"subcommand":{"hop":{}}}}`, "module"},
		{"empty module", `{"description":"Invalid","module":""}`, "module"},
		{"retired role", `{"description":"Invalid","module":"github.com/opencharly/plugin-hop","provide":{"command":{"hop":{}}}}`, "command"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input map[string]any
			if err := json.Unmarshal([]byte(tc.document), &input); err != nil {
				t.Fatal(err)
			}
			err := climodel.ValidateGenerated("#Candy", input)
			if tc.rejected != "" {
				if err == nil || !strings.Contains(err.Error(), tc.rejected) {
					t.Fatalf("expected refusal naming %q: %v", tc.rejected, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var candy spec.Candy
			if err := json.Unmarshal([]byte(tc.document), &candy); err != nil {
				t.Fatal(err)
			}
			value, present := input["module"]
			if present && string(candy.Module) != value || !present && candy.Module != "" {
				t.Fatalf("JSON module = %q, input = %v", candy.Module, value)
			}
			encodedJSON, err := json.Marshal(candy)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(encodedJSON), `"module":`) != present {
				t.Fatalf("JSON module presence changed: %s", encodedJSON)
			}
			encodedYAML, err := yaml.Marshal(candy)
			if err != nil {
				t.Fatal(err)
			}
			var roundTrip spec.Candy
			if err := yaml.Unmarshal(encodedYAML, &roundTrip); err != nil {
				t.Fatal(err)
			}
			if roundTrip.Module != candy.Module || strings.Contains(string(encodedYAML), "module:") != present {
				t.Fatalf("YAML module changed: %s", encodedYAML)
			}
		})
	}
}
