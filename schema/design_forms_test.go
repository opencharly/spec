package schema_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// TestTheDriverTablesAreDesigns holds every column of every row of the two driver tables to DESIGN.cue
// (D-DRV-1, D-DRV-3): a driver refuses what its row does not state, so a column that is missing here is
// a refusal of something the driver can do.
func TestTheDriverTablesAreDesigns(t *testing.T) {
	design := cuecontext.New().CompileString(designCue(t))
	composed := compileShipped(t)
	rows := func(where, pkg string, root cue.Value, table string) map[string]any {
		raw, err := root.LookupPath(cue.MakePath(cue.Hid(table, pkg))).MarshalJSON()
		if err != nil {
			t.Fatalf("%s: %s: %v", where, table, err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if len(out) == 0 {
			t.Fatalf("%s: %s has no rows, so nothing is compared", where, table)
		}
		return out
	}
	for _, table := range []string{"_subsystem", "_driver"} {
		want, got := rows("DESIGN.cue", ":design", design, table), rows("spec", "_", composed, table)
		for word, row := range want {
			if !reflect.DeepEqual(got[word], row) {
				t.Errorf("%s.%s is %v, and DESIGN.cue has %v", table, word, got[word], row)
			}
		}
		for word := range got {
			if want[word] == nil {
				t.Errorf("%s.%s is no row of DESIGN.cue", table, word)
			}
		}
	}
}

// TestDefinitionsTakeWhatDesignTakes gives each definition a value DESIGN takes and one it refuses.
func TestDefinitionsTakeWhatDesignTakes(t *testing.T) {
	root := compileShipped(t)
	ctx := cuecontext.New()
	const check = `{check: "a", command: "true", `
	for _, c := range []struct {
		rule, def, body string
		ok              bool
	}{
		{"path_append adds after what PATH holds", "#ActionEnv", `{name: "PATH", value: "/opt/a/bin", append: true}`, true},
		{"append is a bool", "#ActionEnv", `{name: "PATH", value: "/opt/a/bin", append: "yes"}`, false},

		{"D-CANDY-2", "#Content", `{package: ["curl", "npm:a", {name: "npm:b", config: {x: 1}}]}`, true},
		{"D-CANDY-2: a name twice", "#Content", `{package: ["curl", "curl"]}`, false},
		{"D-CANDY-2: a name twice, once with config", "#Content", `{package: ["npm:a", {name: "npm:a", config: {x: 1}}]}`, false},
		{"D-CANDY-2: a name twice, with other config", "#Content", `{package: [{name: "npm:a", config: {x: 1}}, {name: "npm:a", config: {x: 2}}]}`, false},

		{"D-SCH-7", "#Content", `{var: {VERSION: "1", HOME_DIR: "/a"}}`, true},
		{"D-SCH-7: a name charly supplies", "#Content", `{var: {HOME: "/a"}}`, false},
		{"D-SCH-7: a name charly supplies", "#Content", `{var: {BUILD_ARCH: "x"}}`, false},

		{"D-VERB-7: on: with no phase", "#Step", check + `on: {node: "web"}}`, true},
		{"D-VERB-7: on: observes the deployment", "#Step", check + `on: {node: "web"}, phase: "deployment"}`, true},
		{"D-VERB-7: on: never observes the artifact", "#Step", check + `on: {node: "web"}, phase: "artifact"}`, false},
		{"D-VERB-7: no on:", "#Step", check + `phase: "artifact"}`, true},

		{"D-VAL-2: a harness step's skills", "#Step", `{harness_run: "a", skill: ["core.deploy", "pod"]}`, true},
		{"D-VAL-2: a skill twice", "#Step", `{harness_run: "a", skill: ["pod", "pod"]}`, false},
		{"D-VAL-2: a skill's owner in an import", "#Skill", `{description: "d", location: "a/SKILL.md", family: "core", owner: "layers.git"}`, true},
		{"D-VAL-2: an owner that is no reference", "#Skill", `{description: "d", location: "a/SKILL.md", family: "core", owner: "Git Layer"}`, false},

		{"D-HW-7", "#IsolationWord", `"userns"`, true},
		{"D-HW-7: a word of no row", "#IsolationWord", `"chroot"`, false},

		{"D-PROTO-8", "#CommandDeadline", `{deadline: "30m"}`, true},
		{"D-PROTO-8: required", "#CommandDeadline", `{}`, false},
		{"D-PROTO-8: above zero", "#CommandDeadline", `{deadline: "0s"}`, false},

		{"D-CLI-8: one command", "#Command", `{deadline: "60s", argument: {deep?: bool}}`, true},
		{"D-CLI-8: subcommands", "#Command", `{build: {deadline: "6h", mutates: true, argument: {box?: string}, place: ["box"]}, "new project": {deadline: "60s", argument: {}}}`, true},
		{"D-CLI-8: the rest of the line", "#CommandRow", `{deadline: "60s", argument: {tool: [...string]}, rest: "tool"}`, true},
		{"D-CLI-8: a command that takes the keys of its terminal", "#CommandRow", `{deadline: "60s", interactive: true, argument: {}}`, true},
		{"D-CLI-8: interactive is yes or no", "#CommandRow", `{deadline: "60s", interactive: "yes", argument: {}}`, false},
		{"D-CLI-8: a subcommand in capitals", "#CommandTable", `{Build: {deadline: "60s", argument: {}}}`, false},
		{"D-CLI-8: a row without a deadline", "#CommandRow", `{argument: {}}`, false},
		{"D-CLI-8: a row without arguments", "#CommandRow", `{deadline: "60s"}`, false},
		{"D-CLI-8: an argument in two places", "#CommandRow", `{deadline: "60s", argument: {}, place: ["box", "box"]}`, false},
		{"D-CLI-8: an empty list of places", "#CommandRow", `{deadline: "60s", argument: {}, place: []}`, false},
		{"D-CLI-8: a rest that is no name", "#CommandRow", `{deadline: "60s", argument: {}, rest: "Tool"}`, false},

		{"D-ROLE-6: a word", "#Key", `"verb:status"`, true},
		{"D-ROLE-6: a word with its namespace", "#Key", `"subcommand:my-lab.status"`, true},
		{"D-ROLE-6: a method of core", "#Key", `"host:core"`, true},
		{"D-ROLE-6: two namespaces", "#Key", `"verb:a.b.status"`, false},
		{"D-ROLE-6: a method of core in a namespace", "#Key", `"host:lab.core"`, false},
		{"D-ROLE-6: a word that starts with a dot", "#Key", `"verb:.status"`, false},

		{"D-PROTO-10: a chunk", "#Stream", `{chunk: {stream: "stdin", data: "aGk="}}`, true},
		{"D-PROTO-10: a resize", "#Stream", `{resize: {height: 24, width: 80}}`, true},
		{"D-PROTO-10: an exit", "#Stream", `{exit: {exit_status: 0}}`, true},
		{"D-PROTO-10: an exit has a status", "#Stream", `{exit: {}}`, false},
		{"D-PROTO-10: one arm", "#Stream", `{exit: {exit_status: 0}, resize: {height: 24, width: 80}}`, false},
		{"D-PROTO-10: a word of the agent's terminal", "#Stream", `{chunk: {stream: "terminal", data: ""}}`, false},
		{"D-PROTO-10: no window without a line", "#Stream", `{resize: {height: 0, width: 80}}`, false},

		{"D-PROTO-15: a stage's variables", "#StepInput", `{node: "web", step: [` + check + `}], env: {RUN: "1"}}`, true},
		{"D-PROTO-15: env holds text", "#StepInput", `{node: "web", step: [], env: {RUN: 1}}`, false},

		{"D-SCH-5: the release the entry gave", "#MigrateInput", `{identity: "web", body: {}, tag: "v2026.351.1835", referrer: []}`, true},
		{"D-SCH-5: a built-in plugin", "#MigrateInput", `{identity: "web", body: {}, referrer: []}`, true},
		{"D-SCH-5: a tag that is none", "#MigrateInput", `{identity: "web", body: {}, tag: "a b", referrer: []}`, false},
		{"D-SCH-5: the referrers taken over", "#MigrateOutput", `{body: {}, change: ["took web-check over"], absorb: ["web-check"]}`, true},
		{"D-SCH-5: absorb names nodes", "#MigrateOutput", `{body: {}, change: [], absorb: ["Web Check"]}`, false},
	} {
		def := root.LookupPath(cue.ParsePath(c.def))
		if !def.Exists() {
			t.Errorf("%s: no definition %s", c.rule, c.def)
			continue
		}
		if err := def.Unify(ctx.CompileString(c.body)).Validate(cue.Concrete(true)); (err == nil) != c.ok {
			t.Errorf("%s: %s %s: accepted=%v, want %v: %v", c.rule, c.def, c.body, err == nil, c.ok, err)
		}
	}
}

// TestACheckWithOnHasThePhaseDeployment: the phase is what the check carries, not only what it admits.
func TestACheckWithOnHasThePhaseDeployment(t *testing.T) {
	step := compileShipped(t).LookupPath(cue.ParsePath("#Step"))
	for body, want := range map[string]string{
		`{check: "a", command: "true", on: {node: "web"}}`: "deployment",
		`{check: "a", command: "true"}`:                    "artifact",
	} {
		got, err := step.Unify(cuecontext.New().CompileString(body)).LookupPath(cue.ParsePath("phase")).String()
		if err != nil || got != want {
			t.Errorf("%s: phase %q (%v), want %q", body, got, err, want)
		}
	}
}
