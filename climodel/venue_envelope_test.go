package climodel

import (
	"testing"

	"cuelang.org/go/cue"
	cuejson "cuelang.org/go/encoding/json"
)

// Defaults belong to the canonical CUE arm, not to the integer-preserving
// Go carrier. Validation of the input does not inject defaults into the wire.
func TestCanonicalVenueDefaults(t *testing.T) {
	if err := loadGeneratedSchema(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		wire, path, want string
	}{
		{`{"ssh":{"host":"fixture.invalid"},"access":[]}`, "ssh.port", "22"},
		{`{"container":{"driver":"bubblewrap","name":"fixture"},"access":[]}`, "container.namespace", `"default"`},
		{`{"kube":{"context":"fixture"},"access":[]}`, "kube.namespace", `"default"`},
	}
	def := generatedSchema.value.LookupPath(cue.ParsePath("#VenueOutput"))
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			expr, err := cuejson.Extract("fixture.json", []byte(test.wire))
			if err != nil {
				t.Fatal(err)
			}
			obj := def.Unify(generatedSchema.ctx.BuildExpr(expr))
			got, err := obj.LookupPath(cue.ParsePath(test.path)).MarshalJSON()
			if err != nil || string(got) != test.want {
				t.Fatalf("default %s: got %s want %s: %v", test.path, got, test.want, err)
			}
		})
	}
}
