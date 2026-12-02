package spec

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// A deployment provides what its box does not (D-CAP-3, #DeploymentFields): a vm composes no candy
// chain, so its non-ssh endpoints are declared on the node and published by name (D-PUB-1) —
// the replacement for the retired vm `network.port_forwards`.
func TestDeployProvidesAndPublishesAnEndpoint(t *testing.T) {
	var d Deploy
	src := "provide:\n  endpoint:\n    k8s-api: {port: 6443, transport: tcp, protocol: https}\npublish:\n  k8s-api: {port: auto}\n"
	if err := yaml.Unmarshal([]byte(src), &d); err != nil {
		t.Fatalf("yaml: %v", err)
	}
	if d.Provide == nil || d.Provide.Endpoint["k8s-api"].Port != 6443 || d.Provide.Endpoint["k8s-api"].Transport != "tcp" || d.Provide.Endpoint["k8s-api"].Protocol != "https" {
		t.Fatalf("provide.endpoint not carried: %+v", d.Provide)
	}
	if p := d.Publish["k8s-api"].Port; p == nil || !p.Auto {
		t.Fatalf("publish not carried: %+v", d.Publish)
	}
}
