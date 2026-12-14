package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// DESIGN §16.7 (D-CHK-1, D-CHK-3), D-VERB-3 and D-FLOW-1 as schema: a candy's (and a box's) `on:`
// is a list of `#CheckOn` entries, none named twice; a check step's `on:` is one `#CheckOn`, and no
// other step intent takes one; a pipeline stage checks candies with `candy: [...]`. Each accepted
// shape is the design example's (DESIGN.md "check-instances"), and each rejected one is a design
// negative or the arm rule DESIGN.cue's `#CheckOnAlt` states. Whether an entry names a top-level node
// charly creates (D-VAL-20) needs the whole project, so it is the check plugin's rule and not here.
func TestCheckInstanceSchema(t *testing.T) {
	v := compileShipped(t)
	ctx := cuecontext.New()
	check := func(def, lit string, concrete bool) error {
		u := v.LookupPath(cue.ParsePath(def)).Unify(ctx.CompileString(lit))
		if u.Err() != nil {
			return u.Err()
		}
		return u.Validate(cue.Concrete(concrete))
	}
	accept := []struct{ name, def, lit string }{
		{"design example: on: three boxes and deployments, a check step on one of them", "#Candy", `{
			description: "Ripgrep in the shell, checked on the box alone, as a pod and as a VM."
			on: [{node: "web-shell"}, {node: "web-shell-pod"}, {node: "web-shell-vm"}]
			step: [
				{check: "ripgrep runs", command: "rg --version"},
				{check: "sshd answers in the VM guest", on: {node: "web-shell-vm"}, command: "true"},
			]
		}`},
		{"D-VAL-1: on: is optional", "#Candy", `{description: "d", step: [{run: "r", command: "true", guard: {unless: "true"}}]}`},
		{"D-CHK-1: host realizes nothing", "#Candy", `{description: "d", on: [{host: {}}]}`},
		{"D-CHK-1: an inner node reference is a well-formed #Ref (D-VAL-20 refuses it later)", "#Candy", `{description: "d", on: [{node: "web.helper"}]}`},
		{"D-CHK-1: a box takes on: as a candy does", "#Box", `{description: "d", on: [{node: "web-shell-pod"}, {host: {}}]}`},
		{"D-VERB-3: a check step on the host venue", "#Step", `{check: "c", command: "true", on: {host: {}}}`},
		{"D-FLOW-1: the design example's candy stage", "#Stage", `{candy: ["shell-search", "web-server"], concurrency: 2}`},
	}
	for _, c := range accept {
		for _, concrete := range []bool{false, true} {
			if err := check(c.def, c.lit, concrete); err != nil {
				t.Errorf("%s (concrete=%v): rejected: %v", c.name, concrete, err)
			}
		}
	}
	reject := []struct{ name, def, lit string }{
		{"design negative check-on-twice: an entry named twice", "#Candy", `{description: "d", on: [{host: {}}, {host: {}}]}`},
		{"#CheckOnAlt: both arms in one entry", "#Candy", `{description: "d", on: [{node: "web", host: {}}]}`},
		{"#CheckOnAlt: no arm", "#Candy", `{description: "d", on: [{}]}`},
		{"#CheckOnAlt: closed, an unknown arm", "#Candy", `{description: "d", on: [{pod: "web"}]}`},
		{"#CheckOnAlt: host carries nothing", "#Candy", `{description: "d", on: [{host: {name: "x"}}]}`},
		{"#Ref: a node name is kebab-case", "#Candy", `{description: "d", on: [{node: "Web_Shell"}]}`},
		{"#CheckOnSet: a box's entry named twice", "#Box", `{description: "d", on: [{node: "w"}, {node: "w"}]}`},
		{"D-VERB-3: only a check takes on: (run)", "#Step", `{run: "r", command: "true", on: {host: {}}}`},
		{"D-VERB-3: only a check takes on: (agent-run)", "#Step", `{"agent-run": "r", on: {host: {}}}`},
		{"D-VERB-3: only a check takes on: (agent-check)", "#Step", `{"agent-check": "r", on: {host: {}}}`},
		{"D-VERB-3: only a check takes on: (include)", "#Step", `{include: "r", on: {host: {}}}`},
		{"D-VERB-3: a check's on: is one #CheckOn, not a list", "#Step", `{check: "c", command: "true", on: [{host: {}}]}`},
		{"D-FLOW-1: a candy stage names each candy once", "#Stage", `{candy: ["a", "a"]}`},
	}
	for _, c := range reject {
		if err := check(c.def, c.lit, true); err == nil {
			t.Errorf("%s: %s %s must be rejected", c.name, c.def, c.lit)
		}
	}
}
