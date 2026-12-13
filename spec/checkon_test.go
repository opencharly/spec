package spec

import (
	"encoding/json"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestCheckOnDecode pins the Go side of #CheckOn (D-CHK-1, D-VERB-3): a candy's `on:` decodes into
// typed entries — `host: {}` as a non-nil Host, `node:` as the Ref — and survives a round trip, and
// a check step's `on:` decodes into the step's Op.
func TestCheckOnDecode(t *testing.T) {
	const doc = `description: d
on:
  - node: web-shell
  - host: {}
step:
  - check: sshd answers in the VM guest
    command: "true"
    on: {node: web-shell-vm}
`
	var c Candy
	if err := yaml.Unmarshal([]byte(doc), &c); err != nil {
		t.Fatal(err)
	}
	if len(c.On) != 2 || c.On[0].Node != "web-shell" || c.On[0].Host != nil || c.On[1].Host == nil || c.On[1].Node != "" {
		t.Fatalf("on: decoded as %+v", c.On)
	}
	if len(c.Step) != 1 || c.Step[0].On.Node != "web-shell-vm" {
		t.Fatalf("step on: decoded as %+v", c.Step)
	}
	out, err := yaml.Marshal(c.On)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "- node: web-shell\n- host: {}\n"; got != want {
		t.Fatalf("round trip = %q, want %q", got, want)
	}
}

// TestCheckOnAbsentStaysOutOfLabel: a step without `on:` encodes no `on` key, so the description
// label (D-CANDY-8) of every existing step is byte-identical to the one before `on:` existed.
func TestCheckOnAbsentStaysOutOfLabel(t *testing.T) {
	b, err := json.Marshal(Step{Check: "c", Verb: "command", Input: "true"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"on"`) {
		t.Fatalf("a step without on: encodes %s", b)
	}
}
