package spec

// descent_host_test.go — #DeployTraits/#DescentDescriptor carry the D-NEST-7 host row as DATA
// (D-LAW-8, D-GEN-5): the runtime consults the stamped trait, never the substrate kind word.
// The row shapes are DESIGN.cue's: a nested vm adds device kvm+vhost_net; a nested
// pod/kubernetes adds device fuse+tun and isolation userns.

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestDescentCarriesTheNestedHostRow(t *testing.T) {
	schema := loadVmSchema(t)

	if err := validateDef(t, schema, "#DescentDescriptor", `{transport: "container-exec", host: {device: {kvm: {}, vhost_net: {}}}}`); err != nil {
		t.Fatalf("#DescentDescriptor with a host row: %v", err)
	}
	if err := validateDef(t, schema, "#DeployTraits", `{host: {device: {fuse: {}, tun: {}}, isolation: {userns: {}}}}`); err != nil {
		t.Fatalf("#DeployTraits with an engine host row: %v", err)
	}
	if err := validateDef(t, schema, "#DeployTraits", `{host: {bogus: {}}}`); err == nil {
		t.Fatal("#DeployTraits accepted a non-capability host entry; the row is a #Need")
	}

	var d DescentDescriptor
	if err := yaml.Unmarshal([]byte("transport: container-exec\nhost:\n  device:\n    kvm: {}\n    vhost_net: {}\n"), &d); err != nil {
		t.Fatalf("decode a descent with a host row: %v", err)
	}
	if d.Host == nil {
		t.Fatal("DescentDescriptor.Host = nil, want the declared host row")
	}
	if _, ok := d.Host.Device["kvm"]; !ok {
		t.Fatalf("DescentDescriptor.Host.Device lacks kvm: %+v", d.Host.Device)
	}
}
