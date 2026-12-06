package spec

import (
	"encoding/json"
	"strings"
	"testing"
)

// A deploy's emit options reach the host steps a substrate runs only through the wire:
// LifecycleOptsFromEmit on the host, #DeployVenue.opts to the substrate plugin, and
// EmitOptsFromLifecycle in the plugin's walk. Every serializable field — --dev-local-pkg
// among them — survives the round trip, so a host step on the venue honours the flags the
// deploy was started with.
func TestDeployOptsCrossToTheSubstrateWalk(t *testing.T) {
	in := EmitOpts{
		DryRun: true, AllowRepoChanges: true, AllowRootTasks: true, WithServices: true, AssumeYes: true,
		Verify: true, Pull: true, SkipIncompatible: true, BuilderImageOverride: "arch-builder", DevLocalPkg: true,
	}
	lo := LifecycleOptsFromEmit(in)
	b, err := json.Marshal(DeployVenue{DeployName: "check-cachyos-core", Opts: &lo})
	if err != nil {
		t.Fatalf("marshal venue: %v", err)
	}
	if !strings.Contains(string(b), `"dev_local_pkg":true`) {
		t.Errorf("venue wire form %s carries no dev_local_pkg", b)
	}
	var venue DeployVenue
	if err := json.Unmarshal(b, &venue); err != nil || venue.Opts == nil {
		t.Fatalf("decode venue %s: opts=%v err=%v", b, venue.Opts, err)
	}
	if got := EmitOptsFromLifecycle(*venue.Opts); got != in {
		t.Errorf("round-tripped %+v, want %+v", got, in)
	}
}
