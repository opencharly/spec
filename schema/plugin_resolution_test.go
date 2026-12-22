package schema_test

import (
	"encoding/json"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/spec/internal/schematest"
	"github.com/opencharly/spec/spec"
)

func TestPluginResolutionClosed(t *testing.T) {
	def := schematest.Compile(t).LookupPath(cue.ParsePath("#PluginResolution"))
	if err := def.Err(); err != nil {
		t.Fatal(err)
	}
	ctx := cuecontext.New()
	good := `{"repo":"opencharly/plugin-box","rev":"0123456789abcdef0123456789abcdef01234567","tag":"v2026.356.1234"}`
	if err := def.Unify(ctx.CompileString(good)).Validate(cue.Concrete(true)); err != nil {
		t.Fatal(err)
	}
	var record spec.PluginResolution
	if err := def.Unify(ctx.CompileString(good)).Decode(&record); err != nil {
		t.Fatal(err)
	}
	if string(record.Repo) != "opencharly/plugin-box" || string(record.Rev) != "0123456789abcdef0123456789abcdef01234567" || string(record.Tag) != "v2026.356.1234" {
		t.Fatalf("record loses identity: %+v", record)
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := def.Unify(ctx.CompileBytes(encoded)).Validate(cue.Concrete(true)); err != nil {
		t.Fatal(err)
	}
	var back spec.PluginResolution
	if err := json.Unmarshal(encoded, &back); err != nil || back != record {
		t.Fatalf("identity did not round-trip: %+v %v", back, err)
	}
	var valid map[string]any
	if err := json.Unmarshal([]byte(good), &valid); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, key string
		value     any
		remove    bool
	}{
		{"missing repo", "repo", nil, true}, {"missing rev", "rev", nil, true}, {"missing tag", "tag", nil, true},
		{"short rev", "rev", "0123456", false}, {"branch not CalVer", "tag", "main", false},
		{"invalid repository", "repo", "box", false}, {"derived module", "module", "github.com/opencharly/plugin-box", false},
		{"derived words", "provide", []string{"kind:box"}, false}, {"unexpected digest", "digest", "sha256:example", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := make(map[string]any, len(valid))
			for k, v := range valid {
				row[k] = v
			}
			if tc.remove {
				delete(row, tc.key)
			} else {
				row[tc.key] = tc.value
			}
			if err := def.Unify(ctx.Encode(row)).Validate(cue.Concrete(true)); err == nil {
				t.Fatalf("invalid record accepted: %s", tc.name)
			}
		})
	}
}
