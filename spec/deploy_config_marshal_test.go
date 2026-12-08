package spec

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestDeployConfigMarshalOmitsAnEmptyDeployMap pins the ONE serialization fact the schema-generated
// type changes: the generator puts `,omitempty` on every yaml tag, so an empty per-host `deploy:` map
// is omitted on write, where the hand-written struct emitted `deploy: {}`. The load path treats an
// absent map and an empty one identically (a nil map answers Lookup with "absent"), so the round-trip
// behavior is unchanged while the document no longer carries an empty key.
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
