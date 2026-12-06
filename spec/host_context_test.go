package spec

import (
	"encoding/json"
	"strings"
	"testing"
)

// A check instance's deploy compiles for the build under test, and the compile learns it from the
// request: #DeployCompileRequest.dev_local_pkg crosses the wire (it is defined in CUE, D-SCH-1),
// and HostContext carries the charly-packaging node it resolves only in-process, beside the other
// plugin-populated fields, so the opaque host_context payload stays the four host-computed scalars.
func TestDevLocalPkgCrossesOnTheRequestNotTheHostContext(t *testing.T) {
	req, err := json.Marshal(DeployCompileRequest{Dir: ".", DevLocalPkg: true})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	var back DeployCompileRequest
	if err := json.Unmarshal(req, &back); err != nil || !back.DevLocalPkg {
		t.Fatalf("request %s round-tripped DevLocalPkg=%v (err %v), want true", req, back.DevLocalPkg, err)
	}
	if !strings.Contains(string(req), `"dev_local_pkg":true`) {
		t.Errorf("request wire form %s has no dev_local_pkg", req)
	}

	// Any CandyReader stands in for the node: the field must never reach the wire at all.
	type node struct{ CandyReader }
	hc, err := json.Marshal(HostContext{MachineVenue: true, Distro: "cachyos", DevPackaging: node{}})
	if err != nil {
		t.Fatalf("marshal host context: %v", err)
	}
	if strings.Contains(string(hc), "DevPackaging") {
		t.Errorf("host_context wire form %s carries the in-process DevPackaging", hc)
	}
}
