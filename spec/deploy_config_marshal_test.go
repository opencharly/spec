package spec

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestDeployConfigMarshalOmitsAnEmptyDeployMap pins the generated yaml tag: every field carries
// `,omitempty` (the schema generation convention), so an empty per-host `deploy:` map is omitted on
// write. An absent map and an empty one load identically — a nil map answers Lookup as absent — so
// the omitted key changes no behavior.
func TestDeployConfigMarshalOmitsAnEmptyDeployMap(t *testing.T) {
	out, err := yaml.Marshal(&DeployConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "deploy:") {
		t.Fatalf("marshalled empty DeployConfig = %q, want no `deploy:` key (the generated yaml tag carries omitempty)", out)
	}
	var back DeployConfig
	if err := yaml.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if _, ok := back.Lookup("anything", ""); ok {
		t.Fatal("a document without a deploy map answered Lookup as present")
	}
}
