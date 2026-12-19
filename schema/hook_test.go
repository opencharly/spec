package schema_test

// hook_test.go — the #Hook value contract (schema/hook.cue): the DESIGN §15 hook: kind's typed
// shape, the `location` of its script (D-KIND-6), its event vocabulary and its defaults. The node
// never names the script's language, and the closed definition refuses every field outside that
// shape: a name, an inline script, a trigger, a language.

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
	location: ".agents/hooks/guard-push.sh"
	event: "pre_tool_use"
	matcher: "Bash"
	when: {contains: "git push"}
	mode: "0755"
}`,
		"auxiliary script": `{
	description: "A helper script the harness never calls; a command runs it by path."
	location: ".agents/hooks/helper.py"
	event: "pre_tool_use"
	matcher: "Bash"
	mode: "0755"
	wire: false
}`,
		"minimal node with defaults": `{description: "d", location: "hooks/stop.sh", event: "stop"}`,
		"python script":              `{description: "d", location: "hooks/start.py", event: "session_start"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDefMode(t, "#Hook", body, cue.Concrete(true)); err != nil {
				t.Errorf("#Hook rejects a DESIGN-shaped node:\n%v", err)
			}
		})
	}
}

// TestHook_WireDefaultsTrue — wire defaults to true, and an explicit value is accepted.
func TestHook_WireDefaultsTrue(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"default", `{description: "d", location: "hooks/p.sh", event: "user_prompt_submit"}`},
		{"explicit", `{description: "d", location: "hooks/p.sh", event: "user_prompt_submit", wire: true}`},
	} {
		if err := unifyDefMode(t, "#Hook", tc.body, cue.Concrete(true)); err != nil {
			t.Errorf("#Hook rejected %s:\n%v", tc.name, err)
		}
	}
}

// TestHook_RefusesFieldsOutsideTheShape — the script is at the node's `location`, never authored in
// the node, and the node never names its language: the file at `location` carries it (DESIGN §15).
// The closed definition refuses every field outside that shape.
func TestHook_RefusesFieldsOutsideTheShape(t *testing.T) {
	for name, body := range map[string]string{
		"an inline script":         `{name: "gate.sh", content: "echo hi", trigger: "PreToolUse"}`,
		"a name field":             `{description: "d", location: "hooks/g.sh", event: "pre_tool_use", name: "gate.sh"}`,
		"a content field":          `{description: "d", location: "hooks/g.sh", event: "pre_tool_use", content: "echo hi"}`,
		"a trigger field":          `{description: "d", location: "hooks/g.sh", event: "pre_tool_use", trigger: "PreToolUse"}`,
		"an unknown field":         `{description: "d", location: "hooks/g.sh", event: "pre_tool_use", bogus: true}`,
		"a hook names no language": `{description: "d", event: "pre_tool_use", language: "py"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDef(t, "#Hook", body); err == nil {
				t.Error("#Hook accepted a field outside DESIGN's shape — the closed definition constrains nothing")
			}
		})
	}
}

// TestHook_RequiresAndRefusesValues — description, location and event are required, and each
// field's own vocabulary or type holds.
func TestHook_RequiresAndRefusesValues(t *testing.T) {
	for name, body := range map[string]string{
		"missing description":     `{location: "hooks/g.sh", event: "pre_tool_use"}`,
		"missing location":        `{description: "d", event: "pre_tool_use"}`,
		"escaping location":       `{description: "d", location: "../g.sh", event: "pre_tool_use"}`,
		"missing event":           `{description: "d", location: "hooks/g.sh"}`,
		"native event name":       `{description: "d", location: "hooks/g.sh", event: "PreToolUse"}`,
		"unknown event word":      `{description: "d", location: "hooks/g.sh", event: "pre_push"}`,
		"mode is not a file mode": `{description: "d", location: "hooks/g.sh", event: "pre_tool_use", mode: "755"}`,
		"string when clause":      `{description: "d", location: "hooks/g.sh", event: "pre_tool_use", when: "contains git push"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDefMode(t, "#Hook", body, cue.Concrete(true)); err == nil {
				t.Error("#Hook accepted an invalid value — the field constrains nothing")
			}
		})
	}
}
