package schema_test

// hook_test.go — the #Hook value contract (schema/hook.cue): the DESIGN §15 hook: kind's typed
// shape, its event and language vocabularies and its defaults. The legacy inline-script shape
// (name, content, trigger) is refused by the closed definition.

import (
	"testing"

	"cuelang.org/go/cue"
)

// TestHook_ValidatesDesignShape — the two hook nodes of DESIGN.md's typed-kinds example: a wired
// gate hook with a matcher, a when clause and a mode, and an auxiliary script that is never wired.
func TestHook_ValidatesDesignShape(t *testing.T) {
	for name, body := range map[string]string{
		"wired gate": `{
	description: "Refuses a force-push before it reaches the remote."
	event: "pre_tool_use"
	matcher: "Bash"
	when: {contains: "git push"}
	mode: "0755"
}`,
		"auxiliary script": `{
	description: "A helper script the harness never calls; a command runs it by path."
	event: "pre_tool_use"
	matcher: "Bash"
	mode: "0755"
	wire: false
}`,
		"minimal node with defaults": `{description: "d", event: "stop"}`,
		"python hook":                `{description: "d", event: "session_start", language: "py"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDefMode(t, "#Hook", body, cue.Concrete(true)); err != nil {
				t.Errorf("#Hook rejects a DESIGN-shaped node:\n%v", err)
			}
		})
	}
}

// TestHook_DefaultsFill — language defaults to sh and wire to true.
func TestHook_DefaultsFill(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"language", `{description: "d", event: "user_prompt_submit", language: "sh"}`},
		{"sh and py both accepted", `{description: "d", event: "user_prompt_submit", language: "py", wire: true}`},
	} {
		if err := unifyDefMode(t, "#Hook", tc.body, cue.Concrete(true)); err != nil {
			t.Errorf("#Hook rejected %s:\n%v", tc.name, err)
		}
	}
}

// TestHook_RejectsLegacyShape — the inline-script shape (name, content, trigger) is closed out:
// the body is derived from the node's name and the language, never authored in the node.
func TestHook_RejectsLegacyShape(t *testing.T) {
	for name, body := range map[string]string{
		"legacy inline script": `{name: "gate.sh", content: "echo hi", trigger: "PreToolUse"}`,
		"legacy name field":    `{description: "d", event: "pre_tool_use", name: "gate.sh"}`,
		"legacy content field": `{description: "d", event: "pre_tool_use", content: "echo hi"}`,
		"legacy trigger field": `{description: "d", event: "pre_tool_use", trigger: "PreToolUse"}`,
		"unknown field":        `{description: "d", event: "pre_tool_use", bogus: true}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDef(t, "#Hook", body); err == nil {
				t.Error("#Hook accepted a field outside DESIGN's shape — the closed definition constrains nothing")
			}
		})
	}
}

// TestHook_RequiresAndRefusesValues — description and event are required, and each field's own
// vocabulary or type holds.
func TestHook_RequiresAndRefusesValues(t *testing.T) {
	for name, body := range map[string]string{
		"missing description":     `{event: "pre_tool_use"}`,
		"missing event":           `{description: "d"}`,
		"native event name":       `{description: "d", event: "PreToolUse"}`,
		"unknown event word":      `{description: "d", event: "pre_push"}`,
		"unknown language word":   `{description: "d", event: "pre_tool_use", language: "bash"}`,
		"mode is not a file mode": `{description: "d", event: "pre_tool_use", mode: "755"}`,
		"string when clause":      `{description: "d", event: "pre_tool_use", when: "contains git push"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDefMode(t, "#Hook", body, cue.Concrete(true)); err == nil {
				t.Error("#Hook accepted an invalid value — the field constrains nothing")
			}
		})
	}
}
