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

// TestABrokenComparisonIsNeverMet: a comparison that cannot be made is met neither as it is nor negated.
func TestABrokenComparisonIsNeverMet(t *testing.T) {
	pattern := spec.Matcher{Op: "matches", Text: "("}
	for name, m := range map[string]spec.Matcher{
		"a broken pattern":          pattern,
		"its place in a document":   {Op: "json", Path: &spec.JSONMatch{Path: "a", Match: &pattern}},
		"a document without a path": {Op: "json"},
		"a comparison nobody knows": {Op: "nonsense"},
		"a negation of nothing":     {Op: "not"},
	} {
		for range 3 {
			if Match("x", m) == nil || MatchEach([]string{"x"}, []spec.Matcher{m}) == nil {
				t.Errorf("%s is met: %+v", name, m)
			}
			inner := m
			m = spec.Matcher{Op: "not", Not: &inner}
		}
	}
}

func TestMatchEach(t *testing.T) {
	addresses := []string{"127.0.0.1", "::1"}
	for checks, met := range map[string]bool{
		`{"equals":"::1"}`:                      true,
		`{"equals":"::2"}`:                      false,
		`[{"equals":"::1"},{"matches":"^127"}]`: true,
		`[{"equals":"::1"},{"equals":"::2"}]`:   false,
		`{"not":{"equals":"::1"}}`:              false, // one of them has it
		`{"not":{"equals":"::2"}}`:              true,
		`{"not":{"not":{"equals":"::1"}}}`:      true,
		`[]`:                                    true,
		`null`:                                  true,
	} {
		var c spec.AddressChecks
		if err := json.Unmarshal([]byte(checks), &c); err != nil {
			t.Fatalf("%s: %v", checks, err)
		}
		if err := MatchEach(addresses, c); (err == nil) != met {
			t.Errorf("%s: %v, want met=%v", checks, err, met)
		}
	}
	if MatchEach(nil, []spec.Matcher{{Op: "contains"}}) == nil {
		t.Error("no value at all satisfies a comparison")
	}
	var c spec.AddressChecks
	for _, refused := range []string{`"::1"`, `[["::1"]]`, `{"equals":"a","contains":"b"}`, `5`} {
		if err := json.Unmarshal([]byte(refused), &c); err == nil {
			t.Errorf("%s was read as %+v", refused, c)
		}
	}
}
