package spec

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"gopkg.in/yaml.v3"
)

// TestPluginDeclarationIsTheReferenceMap — a `plugin:` entry has one authored form (D-PLUG-4,
// D-LAW-1): the map {repo, release} with an optional digest, keyed by the plugin's word, the
// repository's name after `plugin-` (#PluginSet). The string form of a reference, a repository
// spelled with its GitHub host, a branch for a release, a malformed digest, the repository's full
// name as the key and a key that is not its repository's word are load errors. Every arm runs the
// runtime gate's concrete validation (sdk/loaderkit), which also refuses a missing required field.
func TestPluginDeclarationIsTheReferenceMap(t *testing.T) {
	gate := cleanDoc(t)
	digest := "sha256:" + strings.Repeat("a", 64)
	entry := func(key, body string) string { return `{plugin: {"` + key + `": ` + body + `}}` }
	for name, doc := range map[string]string{
		"a key and a release":          entry("x", `{repo: "opencharly/plugin-x", release: "v2026.276.1100"}`),
		"a pinned digest":              entry("x", `{repo: "opencharly/plugin-x", release: "v2026.276.1100", digest: "`+digest+`"}`),
		"a repository on another host": entry("x", `{repo: "git.example.org/acme/plugin-x", release: "v2026.276.1100"}`),
		"a word with a hyphen":         entry("kernel-param", `{repo: "opencharly/plugin-kernel-param", release: "v2026.276.1100"}`),
	} {
		if err := gate.Unify(cuecontext.New().CompileString(doc)).Validate(cue.Concrete(true)); err != nil {
			t.Errorf("%s was rejected: %v", name, err)
		}
	}
	for name, c := range map[string]struct{ doc, want string }{
		"a string value":                          {entry("x", `"@github.com/opencharly/plugin-x:v2026.276.1100"`), "plugin.x"},
		"a missing release":                       {entry("x", `{repo: "opencharly/plugin-x"}`), "release"},
		"a host spelling":                         {entry("x", `{repo: "github.com/opencharly/plugin-x", release: "v2026.276.1100"}`), "repo"},
		"a branch":                                {entry("x", `{repo: "opencharly/plugin-x", release: "main"}`), "release"},
		"a malformed digest":                      {entry("x", `{repo: "opencharly/plugin-x", release: "v2026.276.1100", digest: "sha256:abc"}`), "digest"},
		"the repository's full name as the key":   {entry("plugin-x", `{repo: "opencharly/plugin-x", release: "v2026.276.1100"}`), "plugin-plugin-x"},
		"a key that is not its repository's word": {entry("y", `{repo: "opencharly/plugin-x", release: "v2026.276.1100"}`), "plugin-y"},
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
	doc := "plugin:\n    x: {repo: opencharly/plugin-x, release: v2026.276.1100}\n"
	if err := yaml.Unmarshal([]byte(doc), &uf); err != nil {
		t.Fatal(err)
	}
	got := uf.ProjectConfig().Plugin["x"]
	if got.Repo != "opencharly/plugin-x" || got.Release != "v2026.276.1100" {
		t.Fatalf("Config.Plugin = %+v", got)
	}
}
