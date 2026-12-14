package spec

import "testing"

// D-VERB-7: a fact verb defaults to the artifact, a protocol verb and a harness_check to the
// deployment, a written phase wins, and only a check has one.
func TestCheckPhase(t *testing.T) {
	for _, c := range []struct {
		step Step
		want string
	}{
		{Step{Check: "c", Verb: "file"}, "artifact"},
		{Step{Check: "c", Verb: "http"}, "deployment"},
		{Step{Check: "c", Verb: "port", Phase: "ready"}, "ready"},
		{Step{HarnessCheck: "h"}, "deployment"},
		{Step{Run: "r", Command: "true"}, ""},
	} {
		if got := c.step.CheckPhase(); got != c.want {
			t.Errorf("CheckPhase(%+v) = %q, want %q", c.step, got, c.want)
		}
	}
}
