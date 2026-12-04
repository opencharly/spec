package spec

import (
	"encoding/json"
	"strings"
	"testing"
)

// A disposable check bed's deploy compiles for the build under test, and the compile learns it
// from the request: #DeployCompileRequest.dev_local_pkg crosses the wire (it is defined in
// CUE, D-SCH-1), and HostContext carries it only in-process, beside the other plugin-populated
// fields, so the opaque host_context payload stays the four host-computed scalars
// (opencharly/sdk#730).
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

	hc, err := json.Marshal(HostContext{MachineVenue: true, Distro: "cachyos", DevLocalPkg: true})
	if err != nil {
		t.Fatalf("marshal host context: %v", err)
	}
	if strings.Contains(string(hc), "DevLocalPkg") {
		t.Errorf("host_context wire form %s carries the in-process DevLocalPkg", hc)
	}
}
