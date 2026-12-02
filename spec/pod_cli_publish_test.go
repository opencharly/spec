package spec

import (
	"encoding/json"
	"testing"
)

// The pod-lifecycle CLI's `--publish` layer (D-PUB-1) travels to the deploy plugin as the same
// named #Publication map a deployment authors — on all three request shapes — never as
// `host:container` pin strings.
func TestPodCLIRequestsCarryPublish(t *testing.T) {
	const wire = `{"publish":{"web":{"port":41235,"address":"127.0.0.1"},"api":{"port":"auto","address":"127.0.0.1"},"ssh":{"address":"127.0.0.1"}}}`
	check := func(name string, pub map[string]Publication) {
		t.Helper()
		if p := pub["web"].Port; p == nil || p.Pinned != 41235 {
			t.Errorf("%s web: %+v", name, pub)
		}
		if p := pub["api"].Port; p == nil || !p.Auto {
			t.Errorf("%s api: %+v", name, pub)
		}
		if !pub["ssh"].Port.IsDerived() {
			t.Errorf("%s ssh: %+v", name, pub)
		}
	}
	var a PodStartPayload
	var b PodStartOpts
	var c PodConfigSetupRequest
	for name, v := range map[string]any{"PodStartPayload": &a, "PodStartOpts": &b, "PodConfigSetupRequest": &c} {
		if err := json.Unmarshal([]byte(wire), v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	check("PodStartPayload", a.Publish)
	check("PodStartOpts", b.Publish)
	check("PodConfigSetupRequest", c.Publish)
}
