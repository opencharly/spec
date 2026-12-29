package schema_test

import "testing"

// TestTheGrantStoreReportsWhatADriverGrantsAndWhatItCannot holds the value of the `grant` store to its three lists: an
// item the driver grants, a use without one and a need without one, each with the node that wrote it (D-VAL-31, D-HW-2).
func TestTheGrantStoreReportsWhatADriverGrantsAndWhatItCannot(t *testing.T) {
	const item = `{type: "gpu", name: "nvidia", grant: {device: "nvidia.com/gpu=0"}, lease: {resource: "gpu0", mode: "shared"}, node: "web.db"}`
	for doc, valid := range map[string]bool{
		`{item: [], unbound: [], unmet: []}`: true, // nothing is granted to a volume
		`{item: [` + item + `], unbound: [{type: "device", name: "kvm", node: "web"}], unmet: [{type: "gpu", name: "amd", node: "web"}]}`: true,
		`{item: [{type: "cpu", name: "core", grant: {}, node: "web"}], unbound: [], unmet: []}`:                                           true, // no host resource, no lease
		`{item: [{type: "gpu", name: "nvidia", grant: {}}], unbound: [], unmet: []}`:                                                      false,
		`{item: [{grant: {}, node: "web"}], unbound: [], unmet: []}`:                                                                      false,
		`{item: [{type: "gpu", name: "nvidia", node: "web"}], unbound: [], unmet: []}`:                                                    false,
		`{item: [], unbound: [{type: "device", name: "kvm"}], unmet: []}`:                                                                 false,
		`{item: [], unbound: [], unmet: [{node: "web"}]}`:                                                                                 false,
		`{item: [], unbound: [], unmet: [{type: "gpu", name: "amd", node: "web", grant: {}}]}`:                                            false,
		`{item: [], unbound: [], unmet: [], refused: []}`:                                                                                 false,
		`{item: [], unbound: [], unmet: [{type: "tun", node: "web"}]}`:                                                                    true, // a type that is written without a name
		`{item: [], unbound: [], unmet: [{need: "device.kvm", node: "web"}]}`:                                                             false,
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
