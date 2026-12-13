package spec

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"gopkg.in/yaml.v3"
)

// TestPluginDeclarationIsTheReferenceMap — a `plugin:` entry has one authored form, the map
// {repo, release, digest} (D-PLUG-4, D-LAW-1): the string form of a reference, a missing digest
// and a repository spelled with its GitHub host are load errors.
func TestPluginDeclarationIsTheReferenceMap(t *testing.T) {
	gate := cleanDoc(t)
	digest := "sha256:" + strings.Repeat("a", 64)
	entry := func(body string) string { return `{plugin: {"plugin-x": ` + body + `}}` }
	good := entry(`{repo: "opencharly/plugin-x", release: "v2026.276.1100", digest: "` + digest + `"}`)
	if err := gate.Unify(cuecontext.New().CompileString(good)).Validate(cue.Concrete(false)); err != nil {
		t.Fatalf("the reference map was rejected: %v", err)
	}
	for name, doc := range map[string]string{
		"a string value":   entry(`"@github.com/opencharly/plugin-x:v2026.276.1100"`),
		"a missing digest": entry(`{repo: "opencharly/plugin-x", release: "v2026.276.1100"}`),
		"a host spelling":  entry(`{repo: "github.com/opencharly/plugin-x", release: "v2026.276.1100", digest: "` + digest + `"}`),
		"a branch":         entry(`{repo: "opencharly/plugin-x", release: "main", digest: "` + digest + `"}`),
	} {
		v := gate.Unify(cuecontext.New().CompileString(doc))
		if v.Validate(cue.Concrete(true)) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// TestPluginDeclarationReachesTheConfig — the authored map decodes and projects onto the Config
// the ref collection reads.
func TestPluginDeclarationReachesTheConfig(t *testing.T) {
	var uf UnifiedFile
	doc := "plugin:\n    plugin-x: {repo: opencharly/plugin-x, release: v2026.276.1100, digest: 'sha256:" + strings.Repeat("a", 64) + "'}\n"
	if err := yaml.Unmarshal([]byte(doc), &uf); err != nil {
		t.Fatal(err)
	}
	got := uf.ProjectConfig().Plugin["plugin-x"]
	if got.Repo != "opencharly/plugin-x" || got.Release != "v2026.276.1100" {
		t.Fatalf("Config.Plugin = %+v", got)
	}
}
