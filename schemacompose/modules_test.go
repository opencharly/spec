package schemacompose

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"cuelang.org/go/cue"
)

const (
	alphaPath = "github.com/opencharly/plugin-alpha"
	betaPath  = "github.com/opencharly/plugin-beta"
	// A field named like an import hides it, so the imports take names that are no word.
	document = `package document

import (
	_alpha "github.com/opencharly/plugin-alpha/schema"
	_beta "github.com/opencharly/plugin-beta/schema"
	"github.com/opencharly/spec/schema"
)

#NodeAlt: {
	alpha: {alpha!: _alpha.#Alpha}
	beta: {beta!: _beta.#Beta}
}
#Name: schema.#Name
`
)

// pluginTree is a plugin repository: its module declaration, its schema and a file the compose has no
// use for.
func pluginTree(name, specVersion, body string) fstest.MapFS {
	return fstest.MapFS{
		"cue.mod/module.cue": {Data: []byte("module: \"" + name + "\"\nlanguage: version: \"v0.18.0\"\ndeps: \"github.com/opencharly/spec@v0\": v: \"" + specVersion + "\"\n")},
		"schema/body.cue":    {Data: []byte("package schema\n\nimport \"github.com/opencharly/spec/schema\"\n\n" + body)},
		"schema/notes.txt":   {Data: []byte("not a schema")},
	}
}

func pluginTrees() map[string]fs.FS {
	return map[string]fs.FS{
		alphaPath: pluginTree(alphaPath, "v0.2026001.1", "#Alpha: {name!: schema.#Name, item?: #Item}\n#Item: {size!: int}\n"),
		betaPath:  pluginTree(betaPath, "v0.2026350.1", "#Beta: {wait!: schema.#Duration, item?: #Item}\n#Item: {label!: string}\n"),
	}
}

// TestComposeModulesLinksEveryPlugin holds the composed document to the definitions of the plugins it
// imports (D-PAT-2). Both plugins name a definition #Item, which stays each plugin's own.
func TestComposeModulesLinksEveryPlugin(t *testing.T) {
	inst, err := ComposeModules(nil, document, pluginTrees())
	if err != nil {
		t.Fatal(err)
	}
	qualified := pluginTrees()
	beta := qualified[betaPath].(fstest.MapFS)["schema/body.cue"]
	beta.Data = []byte(strings.Replace(string(beta.Data), `spec/schema"`, `spec/schema@v0:schema"`, 1))
	if _, err := ComposeModules(nil, document, qualified); err != nil {
		t.Errorf("a qualified import of the contract package: %v", err)
	}
	for _, c := range []struct {
		kind, node string
		ok         bool
	}{
		{"alpha", `{alpha: {name: "web", item: size: 1}}`, true},
		{"alpha", `{alpha: {name: "Not A Name"}}`, false},
		{"alpha", `{alpha: {name: "web", item: label: "x"}}`, false},
		{"alpha", `{alpha: {name: "web", wait: "5s"}}`, false},
		{"beta", `{beta: {wait: "5s", item: label: "x"}}`, true},
		{"beta", `{beta: {wait: "soon"}}`, false},
	} {
		node := inst.Ctx.CompileString(c.node)
		err := inst.Value.LookupPath(cue.ParsePath("#NodeAlt." + c.kind)).Unify(node).Validate(cue.Concrete(true))
		if (err == nil) != c.ok {
			t.Errorf("%s: accepted=%v, want %v: %v", c.node, err == nil, c.ok, err)
		}
	}
}

// TestComposeModulesRefusals names the module at fault for each tree a compose cannot link.
func TestComposeModulesRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(map[string]fs.FS)
		want []string
	}{
		{"a word nobody serves", func(m map[string]fs.FS) { delete(m, betaPath) }, []string{betaPath}},
		{"a tree without a module", func(m map[string]fs.FS) { delete(m[betaPath].(fstest.MapFS), "cue.mod/module.cue") }, []string{betaPath, "cue.mod/module.cue"}},
		{"a tree without a schema", func(m map[string]fs.FS) {
			delete(m[betaPath].(fstest.MapFS), "schema/body.cue")
			delete(m[betaPath].(fstest.MapFS), "schema/notes.txt")
		}, []string{betaPath, "schema"}},
		{"another module's tree", func(m map[string]fs.FS) { m[betaPath] = m[alphaPath] }, []string{betaPath, alphaPath}},
		{"a definition spec lacks", func(m map[string]fs.FS) {
			m[betaPath] = pluginTree(betaPath, "v0.0.0", "#Beta: {wait!: schema.#NoSuchDefinition}\n")
		}, []string{"#NoSuchDefinition", betaPath + "/schema/body.cue:5:16"}},
		{"a hidden field of spec", func(m map[string]fs.FS) {
			m[betaPath] = pluginTree(betaPath, "v0.0.0", "#Beta: {wait!: or(schema._venueWord)}\n")
		}, []string{"_venueWord", betaPath}},
		{"a plugin that imports another", func(m map[string]fs.FS) {
			m[betaPath].(fstest.MapFS)["schema/body.cue"].Data = []byte("package schema\n\nimport alpha \"" + alphaPath + "/schema\"\n\n#Beta: alpha.#Alpha\n")
		}, []string{betaPath, alphaPath}},
		{"a supplied contract module", func(m map[string]fs.FS) { m[specModulePath] = m[alphaPath] }, []string{specModulePath, "contract module"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			trees := pluginTrees()
			c.edit(trees)
			_, err := ComposeModules(nil, document, trees)
			if err == nil {
				t.Fatal("composed")
			}
			t.Log(err)
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%q does not name %q", err, w)
				}
			}
		})
	}
}

// BenchmarkComposeModules composes a document of forty plugins, about as many as a project's words come
// from.
func BenchmarkComposeModules(b *testing.B) {
	trees, imports, nodes := map[string]fs.FS{}, "", ""
	for i := range 40 {
		word := "w" + strings.Repeat("a", i)
		name := "github.com/opencharly/plugin-" + word
		trees[name] = pluginTree(name, "v0.0.0", "#Body: {name!: schema.#Name, need?: schema.#Need}\n")
		imports += "\t_" + word + " \"" + name + "/schema\"\n"
		nodes += "\t" + word + ": {" + word + "!: _" + word + ".#Body}\n"
	}
	for b.Loop() {
		if _, err := ComposeModules(nil, "package document\n\nimport (\n"+imports+")\n\n#NodeAlt: {\n"+nodes+"}\n", trees); err != nil {
			b.Fatal(err)
		}
	}
}
