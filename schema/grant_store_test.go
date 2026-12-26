package schema_test

import "testing"

// TestTheGrantStoreReportsWhatADriverGrantsAndWhatItCannot holds the value of the `grant` store to its three lists: an
// item the driver grants, a use without one and a need without one, each with the node that wrote it (D-VAL-31, D-HW-2).
func TestTheGrantStoreReportsWhatADriverGrantsAndWhatItCannot(t *testing.T) {
	const item = `{need: "gpu.nvidia", grant: {device: "nvidia.com/gpu=0"}, lease: {resource: "gpu0", mode: "shared"}, node: "web.db"}`
	for doc, valid := range map[string]bool{
		`{item: [], unbound: [], unmet: []}`: true, // nothing is granted to a volume
		`{item: [` + item + `], unbound: [{need: "device.kvm", node: "web"}], unmet: [{need: "gpu.amd", node: "web"}]}`: true,
		`{item: [{need: "cpu.core", grant: {}, node: "web"}], unbound: [], unmet: []}`:                                  true, // no host resource, no lease
		`{item: [{need: "gpu.nvidia", grant: {}}], unbound: [], unmet: []}`:                                             false,
		`{item: [{grant: {}, node: "web"}], unbound: [], unmet: []}`:                                                    false,
		`{item: [{need: "gpu.nvidia", node: "web"}], unbound: [], unmet: []}`:                                           false,
		`{item: [], unbound: [{need: "device.kvm"}], unmet: []}`:                                                        false,
		`{item: [], unbound: [], unmet: [{node: "web"}]}`:                                                               false,
		`{item: [], unbound: [], unmet: [{need: "gpu.amd", node: "web", grant: {}}]}`:                                   false,
		`{item: [], unbound: [], unmet: [], denied: []}`:                                                                false,
	} {
		if err := unifyConcrete(t, "#StoreValue", `{grant: `+doc+`}`); (err == nil) != valid {
			t.Errorf("%s: %v, want valid %t", doc, err, valid)
		}
	}
	if err := unifyConcrete(t, "#PutInput", `{grant: {item: [], unbound: [], unmet: []}, key: {identity: "web"}}`); err == nil {
		t.Error("a plugin put into the grant store, which core alone answers")
	}
}

// TestAVenueCarriesADisplayExactlyWhenItServesOne: the endpoint of a display is there when `access` lists the word, and
// a venue without the word carries none (D-VENUE-5).
func TestAVenueCarriesADisplayExactlyWhenItServesOne(t *testing.T) {
	const display = `, display: {socket: "/run/vnc.sock"}`
	for doc, valid := range map[string]bool{
		`{shell: {}, access: ["exec"]}`:                           true,
		`{shell: {}, access: ["exec", "display"]` + display + `}`: true,
		`{shell: {}, access: ["exec", "display"]}`:                false,
		`{shell: {}, access: ["exec"]` + display + `}`:            false,
	} {
		if err := unifyConcrete(t, "#VenueOutput", doc); (err == nil) != valid {
			t.Errorf("%s: %v, want valid %t", doc, err, valid)
		}
	}
}
