package spec

import (
	"encoding/json"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestStepRoundTrip: each intent decodes from the authored form and writes it back, in YAML and
// in JSON; a check's verb is its one key, `command` included.
func TestStepRoundTrip(t *testing.T) {
	for name, doc := range map[string]string{
		"run a command":   `{run: make it, command: "touch /a", guard: {creates: /a}, run_as: user}`,
		"run a render":    `{run: write it, render: {schema: x, config: {a: 1}, out: /etc/a}, guard: {unless: "true"}}`,
		"run as the user": `{run: make it, command: "touch /a", guard: {creates: /a}, scope: user}`,
		"check command":   `{check: it answers, command: "true", exit_status: 0, on: {node: vm}}`,
		"check mapping":   `{check: page, http: {url: "http://x"}, stdout: {contains: ok}}`,
		"harness check":   `{harness_check: looks right, harness: grader, phase: deployment}`,
		"harness run":     `{harness_run: try it, turn: 3}`,
	} {
		var step Step
		if err := yaml.Unmarshal([]byte(doc), &step); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out, err := json.Marshal(step)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var again Step
		if err := json.Unmarshal(out, &again); err != nil {
			t.Fatalf("%s: %s: %v", name, out, err)
		}
		written, err := yaml.Marshal(again)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var want, got map[string]any
		if err := yaml.Unmarshal([]byte(doc), &want); err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(written, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: wrote %v, want %v", name, got, want)
		}
	}
}

// TestStepRefused: what no arm writes does not decode.
func TestStepRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"no intent":         `{command: "true"}`,
		"two intents":       `{run: a, check: b}`,
		"check, no verb":    `{check: a}`,
		"check, two verbs":  `{check: a, command: "true", file: /a}`,
		"run with a verb":   `{run: a, file: /a}`,
		"check with scope":  `{check: a, command: "true", scope: user}`,
		"retired intent":    `{agent-run: a}`,
		"harness with verb": `{harness_run: a, command: "true"}`,
	} {
		var step Step
		if err := yaml.Unmarshal([]byte(doc), &step); err == nil {
			t.Errorf("%s: %s decoded as %+v", name, doc, step)
		}
	}
}
