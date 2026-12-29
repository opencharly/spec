package climodel_test

import (
	"strings"
	"testing"

	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/climodel"
	"github.com/opencharly/spec/internal/schematest"
)

// D-PROTO-6: a refused message names the field, inside a field of a form as at its top.
func TestARefusedStepNamesTheFieldInsideAField(t *testing.T) {
	ctx := cuecontext.New()
	v := ctx.CompileString(schematest.Source(t))
	for payload, want := range map[string]string{
		`{"check":"c","command":"true","retry":{"attempt":1,"run_when":"x"}}`: "retry.run_when",
		`{"run":"c","command":"true","retry":{"run_when":"x"}}`:               "retry: field not allowed",
		`{"check":"c","command":"true","comment":"x"}`:                        "comment",
		`{"check":"c","command":"true","retry":{"attempt":"two"}}`:            "retry.attempt",
	} {
		var out map[string]any
		err := climodel.ReceiveJSON(ctx, v, "#DeploymentStep", []byte(payload), &out)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "two") {
			t.Errorf("%s: %v, want %s named and no value", payload, err, want)
		}
	}
	var out map[string]any
	if err := climodel.ReceiveJSON(ctx, v, "#DeploymentStep", []byte(`{"check":"c","command":"true"}`), &out); err != nil {
		t.Errorf("a good step: %v", err)
	}
}

// A value that chooses no form keeps the definition's own refusal.
func TestAStepThatChoosesNoFormIsStillRefused(t *testing.T) {
	ctx := cuecontext.New()
	v := ctx.CompileString(schematest.Source(t))
	var out map[string]any
	err := climodel.ReceiveJSON(ctx, v, "#DeploymentStep", []byte(`{"command":"true","retry":{"nope":1}}`), &out)
	if err == nil || !strings.HasPrefix(err.Error(), "#DeploymentStep: ") {
		t.Errorf("no intent: %v", err)
	}
}
