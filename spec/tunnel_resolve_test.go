package spec

import (
	"encoding/json"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// tunnelMeta is a box providing three endpoints; web and admin are published, metrics is not.
func tunnelMeta(scope TunnelYAML) (*BoxMetadata, map[string]PublicationRecord) {
	meta := &BoxMetadata{
		Box:    "demo",
		Tunnel: &scope,
		Endpoint: map[string]Endpoint{
			"web":     {Port: 8080, Protocol: "http"},
			"admin":   {Port: 9090},
			"metrics": {Port: 9100},
		},
	}
	pub := map[string]PublicationRecord{
		"web":   {Address: "127.0.0.1", Port: 41235, Mode: "derived"},
		"admin": {Address: "127.0.0.1", Port: 41236, Mode: "pinned"},
	}
	return meta, pub
}

// D-PUB-1: a tunnel scope names GUEST endpoint ports; each backend is the endpoint's PUBLISHED host port.
func TestTunnelConfigFromMetadata_ScopeNamesGuestPorts(t *testing.T) {
	meta, pub := tunnelMeta(TunnelYAML{Provider: "tailscale", Public: PortScope{Ports: []int{8080}}, Private: PortScope{Ports: []int{9090}}})
	cfg := TunnelConfigFromMetadata(meta, pub)
	if cfg == nil || len(cfg.Ports) != 2 {
		t.Fatalf("want two tunnelled endpoints, got %+v", cfg)
	}
	// sorted by endpoint name: admin, web
	if p := cfg.Ports[0]; p.Port != 41236 || p.BackendPort != 41236 || p.Public || p.Protocol != "http" {
		t.Errorf("admin: got %+v, want private backend 41236 with the default http scheme", p)
	}
	if p := cfg.Ports[1]; p.Port != 41235 || !p.Public || p.Protocol != "http" {
		t.Errorf("web: got %+v, want public backend 41235", p)
	}
}

// An endpoint that was not published has nothing on the host to tunnel to, even under `all`.
func TestTunnelConfigFromMetadata_UnpublishedEndpointSkipped(t *testing.T) {
	meta, pub := tunnelMeta(TunnelYAML{Provider: "tailscale", Public: PortScope{All: true}})
	cfg := TunnelConfigFromMetadata(meta, pub)
	if len(cfg.Ports) != 2 {
		t.Fatalf("want web and admin only, got %+v", cfg.Ports)
	}
	for _, p := range cfg.Ports {
		if p.Port == 9100 || !p.Public {
			t.Errorf("unexpected tunnel port %+v", p)
		}
	}
}

func TestTunnelConfigFromMetadata_NoTunnel(t *testing.T) {
	if cfg := TunnelConfigFromMetadata(&BoxMetadata{Box: "x"}, nil); cfg != nil {
		t.Errorf("want nil without a tunnel, got %+v", cfg)
	}
}

// D-PUB-1/D-PUB-3: a publication port is a number, `auto`, or absent (derived).
func TestPublicationPort_Forms(t *testing.T) {
	var d Deploy
	if err := yaml.Unmarshal([]byte("publish:\n  web: {port: 41235}\n  api: {port: auto}\n  ssh: {}\n"), &d); err != nil {
		t.Fatalf("yaml: %v", err)
	}
	if p := d.Publish["web"].Port; p == nil || p.Pinned != 41235 || p.Auto || p.IsDerived() {
		t.Errorf("web: got %+v, want pinned 41235", p)
	}
	if p := d.Publish["api"].Port; p == nil || !p.Auto || p.IsDerived() {
		t.Errorf("api: got %+v, want auto", p)
	}
	if p := d.Publish["ssh"].Port; !p.IsDerived() {
		t.Errorf("ssh: got %+v, want derived", p)
	}
	for _, bad := range []string{"publish: {web: {port: any}}", "publish: {web: {port: 70000}}", "publish: {web: {port: 0}}"} {
		var x Deploy
		if err := yaml.Unmarshal([]byte(bad), &x); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
	var p PublicationPort
	if err := json.Unmarshal([]byte(`"auto"`), &p); err != nil || !p.Auto {
		t.Errorf("json auto: got %+v %v", p, err)
	}
	if err := json.Unmarshal([]byte(`8080`), &p); err != nil || p.Pinned != 8080 {
		t.Errorf("json 8080: got %+v %v", p, err)
	}
	if b, _ := json.Marshal(PublicationPort{Auto: true}); string(b) != `"auto"` {
		t.Errorf("marshal auto: %s", b)
	}
}

// A derived publication (no port) round-trips in both encodings and stays absent: it is never
// written back as `port: null`, and an explicit null decodes as derived.
func TestPublicationPort_DerivedRoundTrip(t *testing.T) {
	in := Deploy{Publish: map[string]Publication{"web": {Address: "127.0.0.1"}, "api": {Address: "127.0.0.1", Port: &PublicationPort{Auto: true}}}}
	js, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}
	if strings.Contains(string(js), "null") {
		t.Fatalf("json emits null for a derived port: %s", js)
	}
	var back Deploy
	if err := json.Unmarshal(js, &back); err != nil {
		t.Fatalf("json round-trip: %v (%s)", err, js)
	}
	if !back.Publish["web"].Port.IsDerived() || !back.Publish["api"].Port.Auto {
		t.Fatalf("json round-trip: got %+v", back.Publish)
	}
	ys, err := yaml.Marshal(in)
	if err != nil {
		t.Fatalf("yaml marshal: %v", err)
	}
	if strings.Contains(string(ys), "null") || strings.Contains(string(ys), "port: {}") {
		t.Fatalf("yaml emits a derived port: %s", ys)
	}
	var yback Deploy
	if err := yaml.Unmarshal(ys, &yback); err != nil || !yback.Publish["web"].Port.IsDerived() || !yback.Publish["api"].Port.Auto {
		t.Fatalf("yaml round-trip: got %+v %v (%s)", yback.Publish, err, ys)
	}
	var pj Publication
	if err := json.Unmarshal([]byte(`{"port":null,"address":"127.0.0.1"}`), &pj); err != nil || !pj.Port.IsDerived() {
		t.Fatalf("json explicit null: got %+v %v", pj, err)
	}
	var py Publication
	if err := yaml.Unmarshal([]byte("port: null\naddress: 127.0.0.1\n"), &py); err != nil || !py.Port.IsDerived() {
		t.Fatalf("yaml explicit null: got %+v %v", py, err)
	}
}

// The local document's port_range decodes onto DeployConfig and refuses out-of-order bounds.
func TestDeployConfigPortRange(t *testing.T) {
	var dc DeployConfig
	if err := yaml.Unmarshal([]byte("deploy: {}\nport_range: {from: 40000, to: 49999}\n"), &dc); err != nil {
		t.Fatalf("yaml: %v", err)
	}
	if dc.PortRange == nil || *dc.PortRange != (PortRange{From: 40000, To: 49999}) || dc.PortRange.Validate() != nil {
		t.Fatalf("got %+v", dc.PortRange)
	}
	for _, bad := range []PortRange{{From: 50000, To: 40000}, {From: 0, To: 10}, {From: 1, To: 70000}} {
		if bad.Validate() == nil {
			t.Errorf("%+v: want an error", bad)
		}
	}
}
