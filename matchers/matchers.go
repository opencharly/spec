// Package matchers evaluates a spec.Matcher against an observed value: the one
// matcher engine core and the verb plugins share (D-ROLE-5). The value type lives in
// spec/spec (#Matcher); this package imports only the standard library.
package matchers

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/opencharly/spec/spec"
)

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
		if m.Not == nil || m.Not.Op == "" {
			return fmt.Errorf("not: no matcher to negate")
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
