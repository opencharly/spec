// Package matchers evaluates a spec.Matcher against an observed value: the one
// matcher engine core and the verb plugins share (D-ROLE-5). The value type lives in
// spec/spec (#Matcher); this package imports only the standard library.
package matchers

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/opencharly/spec/spec"
)

// MatchEach checks a list of observed values, such as the addresses of a name. Every comparison must hold
// for at least one of them, and a negated one for all of them: `not` says what the list does not have.
func MatchEach(values []string, checks []spec.Matcher) error {
	for _, m := range checks {
		if err := matchOne(values, m); err != nil {
			return err
		}
	}
	return nil
}

func matchOne(values []string, m spec.Matcher) error {
	if err := usable(m); err != nil {
		return err
	}
	if m.Op == "not" {
		if matchOne(values, *m.Not) == nil {
			return fmt.Errorf("%q must not satisfy %s", values, describe(*m.Not))
		}
		return nil
	}
	if !slices.ContainsFunc(values, func(value string) bool { return Match(value, m) == nil }) {
		return fmt.Errorf("none of %q satisfies %s", values, describe(m))
	}
	return nil
}

// usable refuses a comparison that no value can decide, which its negation would otherwise accept for
// every value.
func usable(m spec.Matcher) error {
	switch m.Op {
	case "matches":
		if _, err := regexp.Compile(m.Text); err != nil {
			return fmt.Errorf("bad regex %q: %w", m.Text, err)
		}
	case "not":
		if m.Not == nil || m.Not.Op == "" {
			return fmt.Errorf("not: no matcher to negate")
		}
		return usable(*m.Not)
	case "json":
		if m.Path == nil {
			return fmt.Errorf("json: no path")
		}
		if m.Path.Match != nil {
			return usable(*m.Path.Match)
		}
	case "", "equals", "contains", "lt", "le", "gt", "ge":
	default:
		return fmt.Errorf("unsupported matcher %q", m.Op)
	}
	return nil
}

// Match returns nil when value satisfies the matcher, and otherwise the unmet
// expectation. The zero matcher is absent and matches every value.
func Match(value string, m spec.Matcher) error {
	switch m.Op {
	case "":
		return nil
	case "equals":
		want := ValueString(m.Scalar)
		if strings.TrimRight(value, "\r\n") != want {
			return fmt.Errorf("expected exactly %q", want)
		}
	case "contains":
		if !strings.Contains(value, m.Text) {
			return fmt.Errorf("expected to contain %q", m.Text)
		}
	case "matches":
		re, err := regexp.Compile(m.Text)
		if err != nil {
			return fmt.Errorf("bad regex %q: %w", m.Text, err)
		}
		if !re.MatchString(value) {
			return fmt.Errorf("expected to match /%s/", re.String())
		}
	case "not":
		if err := usable(m); err != nil {
			return err
		}
		if Match(value, *m.Not) == nil {
			return fmt.Errorf("expected NOT to satisfy %s", describe(*m.Not))
		}
	case "json":
		return matchJSON(value, m.Path)
	case "lt", "le", "gt", "ge":
		return matchNumeric(value, m)
	default:
		return fmt.Errorf("unsupported matcher %q", m.Op)
	}
	return nil
}

// matchJSON applies the matcher at a dotted path of a JSON document; a numeric
// segment indexes a list.
func matchJSON(value string, m *spec.JSONMatch) error {
	if m == nil {
		return fmt.Errorf("json: no path")
	}
	var at any
	if err := json.Unmarshal([]byte(value), &at); err != nil {
		return fmt.Errorf("json: observed value is not JSON: %w", err)
	}
	for _, segment := range strings.Split(m.Path, ".") {
		found := false
		switch node := at.(type) {
		case map[string]any:
			at, found = node[segment]
		case []any:
			if n, err := strconv.Atoi(segment); err == nil && n >= 0 && n < len(node) {
				at, found = node[n], true
			}
		}
		if !found {
			return fmt.Errorf("json: no %q in the document", m.Path)
		}
	}
	if m.Match == nil {
		return nil
	}
	observed, ok := at.(string)
	if !ok {
		data, err := json.Marshal(at)
		if err != nil {
			return fmt.Errorf("json: %q: %w", m.Path, err)
		}
		observed = string(data)
	}
	if err := Match(observed, *m.Match); err != nil {
		return fmt.Errorf("json %q: %w", m.Path, err)
	}
	return nil
}

func describe(m spec.Matcher) string {
	data, err := json.Marshal(m)
	if err != nil {
		return m.Op
	}
	return string(data)
}

// matchNumeric compares the observed value, trimmed, with the number.
func matchNumeric(value string, m spec.Matcher) error {
	got, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return fmt.Errorf("%s: observed %q not numeric: %w", m.Op, value, err)
	}
	var ok bool
	switch m.Op {
	case "lt":
		ok = got < m.Number
	case "le":
		ok = got <= m.Number
	case "gt":
		ok = got > m.Number
	case "ge":
		ok = got >= m.Number
	}
	if !ok {
		return fmt.Errorf("expected %s %v (got %v)", m.Op, m.Number, got)
	}
	return nil
}

// ValueString renders a scalar as the text it is compared as. For
// numeric types it renders canonically; for everything else it falls back
// to fmt.Sprint.
//
// Shared by the core check runner and out-of-tree verb plugins.
func ValueString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}
