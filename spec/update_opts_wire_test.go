package spec

import (
	"encoding/json"
	"strings"
	"testing"
)

// A check bed's fresh update re-applies the deployment as the bed's own deploy, so the update
// payload and the rebuild options both carry the bed flag on the wire. Without it the rebuild
// re-deploys as an operator deploy and installs the published package instead of the build
// under test.
func TestUpdateChainCarriesTheBedFlag(t *testing.T) {
	for name, v := range map[string]any{
		"PodUpdatePayload":        PodUpdatePayload{DevLocalPkg: true},
		"DeployTargetRebuildOpts": DeployTargetRebuildOpts{DevLocalPkg: true, RebuildImage: true},
	} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(string(b), `"dev_local_pkg":true`) {
			t.Errorf("%s wire form %s carries no dev_local_pkg", name, b)
		}
	}
	var ro DeployTargetRebuildOpts
	if err := json.Unmarshal([]byte(`{"rebuild_image":true,"dev_local_pkg":true}`), &ro); err != nil || !ro.DevLocalPkg || !ro.RebuildImage {
		t.Errorf("decoded rebuild options %+v (err %v), want both flags", ro, err)
	}
}
