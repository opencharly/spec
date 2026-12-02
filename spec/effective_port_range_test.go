package spec

import "testing"

// DESIGN.cue defaults `port_range` to 40000-49999 where the local document sets none (D-PUB-3,
// #1412); a document's own range wins; a nil config yields the default.
func TestEffectivePortRange(t *testing.T) {
	if got := (*DeployConfig)(nil).EffectivePortRange(); got != (PortRange{From: 40000, To: 49999}) {
		t.Fatalf("nil config: got %+v, want the DESIGN default 40000-49999", got)
	}
	if got := (&DeployConfig{}).EffectivePortRange(); got != DefaultPortRange {
		t.Fatalf("unset port_range: got %+v, want %+v", got, DefaultPortRange)
	}
	own := PortRange{From: 50000, To: 50999}
	if got := (&DeployConfig{PortRange: &own}).EffectivePortRange(); got != own {
		t.Fatalf("set port_range: got %+v, want %+v", got, own)
	}
	if err := DefaultPortRange.Validate(); err != nil {
		t.Fatalf("the default range is invalid: %v", err)
	}
}
