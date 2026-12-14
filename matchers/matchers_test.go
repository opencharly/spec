package matchers

import (
	"encoding/json"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestMatch decodes each authored form and checks it on a value it accepts and one
// it refuses, so every key of #MatcherAlt has an evaluator.
func TestMatch(t *testing.T) {
	cases := []struct{ matcher, pass, fail string }{
		{`{"equals":"a"}`, "a\n", "b"},
		{`{"equals":200}`, "200", "201"},
		{`{"contains":"ll"}`, "hello", "help"},
		{`{"matches":"^v[0-9]+$"}`, "v2", "2"},
		{`{"not":{"contains":"x"}}`, "abc", "axc"},
		{`{"json":{"path":"a.1.b"}}`, `{"a":[0,{"b":1}]}`, `{"a":[0]}`},
		{`{"json":{"path":"n","match":{"gt":2}}}`, `{"n":3}`, `{"n":2}`},
		{`{"lt":10}`, "9", "10"},
		{`{"le":10}`, "10", "11"},
		{`{"gt":1}`, " 2\n", "1"},
		{`{"ge":1}`, "1", "0"},
	}
	for _, c := range cases {
		var m spec.Matcher
		if err := json.Unmarshal([]byte(c.matcher), &m); err != nil {
			t.Fatalf("%s: %v", c.matcher, err)
		}
		if err := Match(c.pass, m); err != nil {
			t.Errorf("%s on %q: %v", c.matcher, c.pass, err)
		}
		if Match(c.fail, m) == nil {
			t.Errorf("%s on %q: want a mismatch", c.matcher, c.fail)
		}
		data, err := json.Marshal(m)
		if err != nil || string(data) != c.matcher {
			t.Errorf("round trip of %s = %s, %v", c.matcher, data, err)
		}
	}
}

// TestRefusedMatchers: a matcher is exactly one comparison of the closed set; a bare
// scalar and a negated-key spelling are not matchers.
func TestRefusedMatchers(t *testing.T) {
	for _, doc := range []string{
		`"PONG"`, `{}`, `{"equals":"a","contains":"b"}`, `{"not_contains":"x"}`,
		`{"lt":"10"}`, `{"equals":null}`,
	} {
		var m spec.Matcher
		if err := json.Unmarshal([]byte(doc), &m); err == nil {
			t.Errorf("%s: want a refusal, got %+v", doc, m)
		}
	}
}
