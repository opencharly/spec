package spec

import (
	"encoding/json"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The deploy-state patch carries a deployment's authored publication overrides (D-PUB-1) beside
// its realized publications, so a bed's or a CLI's `publish:` reaches the per-host entry the way
// volume and env do.
func TestSaveDeployStateInputCarriesPublish(t *testing.T) {
	var in SaveDeployStateInput
	if err := yaml.Unmarshal([]byte("publish:\n  web: {port: 41235}\n  api: {port: auto}\n  ssh: {}\n"), &in); err != nil {
		t.Fatalf("yaml: %v", err)
	}
	if p := in.Publish["web"].Port; p == nil || p.Pinned != 41235 {
		t.Fatalf("web: got %+v", in.Publish)
	}
	if p := in.Publish["api"].Port; p == nil || !p.Auto {
		t.Fatalf("api: got %+v", in.Publish)
	}
	if !in.Publish["ssh"].Port.IsDerived() {
		t.Fatalf("ssh: got %+v", in.Publish)
	}
	js, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("json: %v", err)
	}
	var back SaveDeployStateInput
	if err := json.Unmarshal(js, &back); err != nil || back.Publish["web"].Port.Pinned != 41235 || !back.Publish["ssh"].Port.IsDerived() {
		t.Fatalf("json round-trip: %+v %v (%s)", back.Publish, err, js)
	}
}
