package spec

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"gopkg.in/yaml.v3"
)

// TestPluginDeclarationIsTheReferenceString — a `plugin:` entry has one authored form (D-PLUG-4,
// D-REF-3): the repository reference string `'@<host>/<owner>/<name>:<tag or rev>'`, keyed by the
// plugin's word, the repository's name after `plugin-` (#PluginSet). Any tag or a rev is taken; the
// map form, a reference without a tag, a reference without a host, the repository's full name as
// the key and a key that is not its repository's word are load errors. Every arm runs the runtime
// gate's concrete validation (sdk/loaderkit).
func TestPluginDeclarationIsTheReferenceString(t *testing.T) {
	gate := cleanDoc(t)
	rev := strings.Repeat("a", 40)
	entry := func(key, body string) string { return `{plugin: {"` + key + `": ` + body + `}}` }
	for name, doc := range map[string]string{
		"a release tag":                entry("x", `"@github.com/opencharly/plugin-x:v2026.276.1100"`),
		"a branch":                     entry("x", `"@github.com/opencharly/plugin-x:main"`),
		"latest":                       entry("x", `"@github.com/opencharly/plugin-x:latest"`),
		"a rev":                        entry("x", `"@github.com/opencharly/plugin-x:`+rev+`"`),
		"a repository on another host": entry("x", `"@git.example.org/acme/plugin-x:v2026.276.1100"`),
		"a word with a hyphen":         entry("kernel-param", `"@github.com/opencharly/plugin-kernel-param:v2026.276.1100"`),
	} {
		if err := gate.Unify(cuecontext.New().CompileString(doc)).Validate(cue.Concrete(true)); err != nil {
			t.Errorf("%s was rejected: %v", name, err)
		}
	}
	for name, c := range map[string]struct{ doc, want string }{
		"the map form":                            {entry("x", `{repo: "opencharly/plugin-x", release: "v2026.276.1100"}`), "plugin.x"},
		"a reference without a tag":               {entry("x", `"@github.com/opencharly/plugin-x"`), "plugin.x"},
		"a reference without a host":              {entry("x", `"@opencharly/plugin-x:v2026.276.1100"`), "plugin.x"},
		"the repository's full name as the key":   {entry("plugin-x", `"@github.com/opencharly/plugin-x:v2026.276.1100"`), "plugin-plugin-x"},
		"a key that is not its repository's word": {entry("y", `"@github.com/opencharly/plugin-x:v2026.276.1100"`), "plugin-y"},
	} {
		err := gate.Unify(cuecontext.New().CompileString(c.doc)).Validate(cue.Concrete(true))
		if err == nil {
			t.Errorf("%s was accepted", name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s was refused for the wrong reason (want %q): %v", name, c.want, err)
		}
	}
}

// TestPluginDeclarationReachesTheConfig — the authored map decodes and projects onto the Config
// the ref collection reads.
func TestPluginDeclarationReachesTheConfig(t *testing.T) {
	var uf UnifiedFile
	doc := "plugin:\n    x: '@github.com/opencharly/plugin-x:v2026.276.1100'\n"
	if err := yaml.Unmarshal([]byte(doc), &uf); err != nil {
		t.Fatal(err)
	}
	got := uf.ProjectConfig().Plugin["x"]
	if got != "@github.com/opencharly/plugin-x:v2026.276.1100" {
		t.Fatalf("Config.Plugin = %+v", got)
	}
}
