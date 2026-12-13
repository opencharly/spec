package spec

import (
	"reflect"
	"testing"

	"go.yaml.in/yaml/v4"
)

// answerDoc is the authored #Answer shape (DESIGN.cue: `#Answer: {expect?: #Matcher,
// unanswered: *"refused" | or(_answerWord)}`), decoded through the YAML decoder exactly as
// the pipeline loader decodes a project file.
type answerDoc struct {
	Expect Matcher `yaml:"expect"`
}

// TestMatcherUnmarshalYAML_OperatorMap: without Matcher's UnmarshalYAML the YAML decoder
// reads only the json-tagged `op`/`value` fields, so the authored operator-map form
// `expect: {equals: "yes"}` lowers to the zero Matcher and #Answer.expect (D-FLOW-3) is
// empty with no error.
func TestMatcherUnmarshalYAML_OperatorMap(t *testing.T) {
	var d answerDoc
	if err := yaml.Unmarshal([]byte("expect:\n  equals: \"yes\"\n"), &d); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if d.Expect.Op != "equals" || d.Expect.Value != "yes" {
		t.Fatalf("expect = {Op:%q Value:%v}, want {Op:\"equals\" Value:\"yes\"}", d.Expect.Op, d.Expect.Value)
	}
}

// TestMatcherUnmarshalYAML_Forms proves the YAML read path accepts exactly the
// shapes UnmarshalJSON accepts: the canonical {op, value} mapping, the
// operator-map, a bare scalar (implicit equality), and null / empty (the zero
// matcher, the inverse of MarshalYAML's zero case).
func TestMatcherUnmarshalYAML_Forms(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want Matcher
	}{
		{"operator-map", "expect:\n  equals: \"yes\"\n", Matcher{Op: "equals", Value: "yes"}},
		{"operator-map contains", "expect:\n  contains: \"needle\"\n", Matcher{Op: "contains", Value: "needle"}},
		{"canonical struct", "expect:\n  op: equals\n  value: \"yes\"\n", Matcher{Op: "equals", Value: "yes"}},
		{"bare scalar", "expect: PONG\n", Matcher{Op: "equals", Value: "PONG"}},
		{"null", "expect: null\n", Matcher{}},
		{"empty", "expect:\n", Matcher{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var d answerDoc
			if err := yaml.Unmarshal([]byte(tc.doc), &d); err != nil {
				t.Fatalf("decode %q: %v", tc.doc, err)
			}
			if d.Expect.Op != tc.want.Op || !reflect.DeepEqual(d.Expect.Value, tc.want.Value) {
				t.Fatalf("expect = {Op:%q Value:%#v}, want {Op:%q Value:%#v}",
					d.Expect.Op, d.Expect.Value, tc.want.Op, tc.want.Value)
			}
		})
	}
}

// TestMatcherYAMLRoundTrip proves the YAML write path (MarshalYAML) and the read
// path (UnmarshalYAML) are inverses, so a decoded matcher re-encodes to the
// canonical operator-map and decodes back identically.
func TestMatcherYAMLRoundTrip(t *testing.T) {
	for _, want := range []Matcher{
		{Op: "equals", Value: "yes"},
		{Op: "contains", Value: "needle"},
		{Op: "matches", Value: "^v[0-9]+$"},
	} {
		out, err := yaml.Marshal(struct {
			Expect Matcher `yaml:"expect"`
		}{want})
		if err != nil {
			t.Fatalf("marshal %+v: %v", want, err)
		}
		var d answerDoc
		if err := yaml.Unmarshal(out, &d); err != nil {
			t.Fatalf("unmarshal %q: %v", out, err)
		}
		if d.Expect.Op != want.Op || !reflect.DeepEqual(d.Expect.Value, want.Value) {
			t.Fatalf("round-trip of %+v through %q = {Op:%q Value:%#v}", want, out, d.Expect.Op, d.Expect.Value)
		}
	}
}
