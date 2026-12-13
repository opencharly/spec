package spec

import (
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestMatcherYAML: an authored matcher decodes to its comparison and encodes back,
// and a bare scalar is refused (D-VERB-3).
func TestMatcherYAML(t *testing.T) {
	var d struct {
		Expect Matcher `yaml:"expect"`
	}
	if err := yaml.Unmarshal([]byte("expect:\n  not:\n    equals: \"yes\"\n"), &d); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if d.Expect.Op != "not" || d.Expect.Not == nil || d.Expect.Not.Scalar != "yes" {
		t.Fatalf("expect = %+v", d.Expect)
	}
	out, err := yaml.Marshal(d)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	again := d
	again.Expect = Matcher{}
	if err := yaml.Unmarshal(out, &again); err != nil || again.Expect.Not == nil || again.Expect.Not.Scalar != "yes" {
		t.Fatalf("round trip of %q = %+v, %v", out, again.Expect, err)
	}
	if err := yaml.Unmarshal([]byte("expect: PONG\n"), &d); err == nil {
		t.Fatal("a bare scalar was accepted as a matcher")
	}
}
