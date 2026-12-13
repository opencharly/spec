package spec

import (
	"encoding/json"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The deploy-state patch carries a deployment's mount placements (D-VOL-2) the way it carries its
// publication overrides, so a CLI's placement reaches the per-host entry's `mount:`.
func TestSaveDeployStateInputCarriesMount(t *testing.T) {
	var in SaveDeployStateInput
	if err := yaml.Unmarshal([]byte("mount:\n  vault: {type: bind, host: /srv/vault}\n  cache: {type: encrypted}\n"), &in); err != nil {
		t.Fatalf("yaml: %v", err)
	}
	if m := in.Mount["vault"]; m.Type != "bind" || m.Host != "/srv/vault" {
		t.Fatalf("vault: got %+v", in.Mount)
	}
	if m := in.Mount["cache"]; m.Type != "encrypted" {
		t.Fatalf("cache: got %+v", in.Mount)
	}
	js, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("json: %v", err)
	}
	var back SaveDeployStateInput
	if err := json.Unmarshal(js, &back); err != nil || back.Mount["vault"].Host != "/srv/vault" || back.Mount["cache"].Type != "encrypted" {
		t.Fatalf("json round-trip: %+v %v (%s)", back.Mount, err, js)
	}
}
