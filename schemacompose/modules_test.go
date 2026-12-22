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
	// document is what core derives from a registry of two plugins: alpha serves a kind and the
	// capability type `cpu`, beta a kind. A field named like an import hides it, so the imports take
	// names that are no word.
	document = `package document

import (
	"list"

	_alpha "github.com/opencharly/plugin-alpha/schema"
	_beta "github.com/opencharly/plugin-beta/schema"
	"github.com/opencharly/spec/schema"
)

#NodeAlt: {
	alpha: {alpha!: _alpha.#Alpha}
	beta: {beta!: _beta.#Beta}
}
#PackageManager: or(["dnf", "pacman"])
#DriverWord:     or(_drivers)
#InnerCandyName: schema.#Name & !~"^(alpha|beta)$"
_drivers: list.Concat([["podman"], ["crun"]])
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
	alpha := pluginTree(alphaPath, "v0.2026001.1", "#Alpha: {name!: schema.#Name, item?: #Item, inner?: [schema.#InnerCandyName]: _plain, local?: {_plain: 1, one: _plain}}\n#AlphaApi: {word!: schema.#Word}\n#Item: {size!: _size}\n")
	alpha["schema/more.cue"] = &fstest.MapFile{Data: []byte("package schema\n\nimport \"strings\"\n\n_size: int\n_plain: {text!: strings.MinRunes(1)}\n")}
	return map[string]fs.FS{
		alphaPath: alpha,
		betaPath:  pluginTree(betaPath, "v0.2026350.1", "#Beta: {wait!: schema.#Duration, item?: #Item}\n#Item: {label!: string, deep?: {manager?: [...{word!: schema.#PackageManager}], driver?: schema.#DriverWord}}\n"),
	}
}

func composed(t *testing.T, trees map[string]fs.FS) func(kind, node string) error {
	t.Helper()
	inst, err := ComposeDocument(nil, document, trees)
	if err != nil {
		t.Fatal(err)
	}
	return func(kind, node string) error {
		return inst.Value.LookupPath(cue.ParsePath("#NodeAlt." + kind)).Unify(inst.Ctx.CompileString(node)).Validate(cue.Concrete(true))
	}
}

// TestComposeDocumentLinksEveryPackage holds the composed document to the definitions of the plugins it
// uses (D-PAT-2) and each placeholder to the shape core gives it, however deep it stands (D-SCH-12). Both
// plugins name a definition #Item, which stays each plugin's own.
func TestComposeDocumentLinksEveryPackage(t *testing.T) {
	validate := composed(t, pluginTrees())
	for _, c := range []struct {
		kind, node string
		ok         bool
	}{
		{"alpha", `{alpha: {name: "web", item: size: 1}}`, true},
		{"alpha", `{alpha: {name: "Not A Name"}}`, false},
		{"alpha", `{alpha: {name: "web", item: label: "x"}}`, false},
		{"alpha", `{alpha: {name: "web", wait: "5s"}}`, false},
		{"alpha", `{alpha: {name: "web", local: one: 1}}`, true},
		{"alpha", `{alpha: {name: "web", local: one: text: "x"}}`, false},
		{"alpha", `{alpha: {name: "web", inner: other: text: "x"}}`, true},
		{"alpha", `{alpha: {name: "web", inner: other: text: ""}}`, false},
		{"alpha", `{alpha: {name: "web", inner: beta: text: "x"}}`, false},
		{"beta", `{beta: {wait: "5s", item: label: "x"}}`, true},
		{"beta", `{beta: {wait: "soon"}}`, false},
		{"beta", `{beta: {wait: "5s", item: {label: "x", deep: {manager: [{word: "dnf"}], driver: "crun"}}}}`, true},
		{"beta", `{beta: {wait: "5s", item: {label: "x", deep: manager: [{word: "apt"}]}}}`, false},
		{"beta", `{beta: {wait: "5s", item: {label: "x", deep: driver: "docker"}}}`, false},
	} {
		if err := validate(c.kind, c.node); (err == nil) != c.ok {
			t.Errorf("%s: accepted=%v, want %v: %v", c.node, err == nil, c.ok, err)
		}
	}
}

// TestComposeDocumentImportForms covers the two spellings of an import and the one thing a plugin may
// use of another plugin, an api's messages (D-MOD-1).
func TestComposeDocumentImportForms(t *testing.T) {
	trees := pluginTrees()
	trees[betaPath] = pluginTree(betaPath, "v0.0.0", "#Beta: {wait!: schema.#Duration}\n")
	beta := trees[betaPath].(fstest.MapFS)
	beta["schema/body.cue"].Data = []byte(strings.Replace(string(beta["schema/body.cue"].Data), `spec/schema"`, `spec/schema@v0:schema"`, 1))
	beta["schema/call.cue"] = &fstest.MapFile{Data: []byte("package schema\n\nimport alpha \"" + alphaPath + "/schema\"\n\n#Beta: {call?: alpha.#AlphaApi}\n")}
	validate := composed(t, trees)
	if err := validate("beta", `{beta: {wait: "5s", call: word: "x_y"}}`); err != nil {
		t.Error(err)
	}
	if err := validate("beta", `{beta: {wait: "5s", call: word: "X"}}`); err == nil {
		t.Error("a message the api refuses is accepted")
	}
}

// TestComposeDocumentRefusals names what is at fault for each input a compose cannot link.
func TestComposeDocumentRefusals(t *testing.T) {
	body := func(m map[string]fs.FS, text string) { m[betaPath] = pluginTree(betaPath, "v0.0.0", text) }
	for _, c := range []struct {
		name string
		edit func(m map[string]fs.FS, document *string)
		want []string
	}{
		{"a word nobody serves", func(m map[string]fs.FS, _ *string) { delete(m, betaPath) }, []string{betaPath, "document.cue:7:2"}},
		{"a tree without a module", func(m map[string]fs.FS, _ *string) { delete(m[betaPath].(fstest.MapFS), "cue.mod/module.cue") }, []string{betaPath, "cue.mod/module.cue"}},
		{"a tree without a schema", func(m map[string]fs.FS, _ *string) { delete(m[betaPath].(fstest.MapFS), "schema/body.cue") }, []string{betaPath, "holds no CUE file"}},
		{"another module's tree", func(m map[string]fs.FS, _ *string) { m[betaPath] = m[alphaPath] }, []string{betaPath, alphaPath}},
		{"a definition spec lacks", func(m map[string]fs.FS, _ *string) { body(m, "#Beta: {wait!: schema.#NoSuch}\n") }, []string{"#NoSuch", betaPath + "/schema/body.cue:5:16"}},
		{"a hidden field of spec", func(m map[string]fs.FS, _ *string) { body(m, "#Beta: {wait!: or(schema._venueWord)}\n") }, []string{"_venueWord", "hidden", betaPath}},
		{"a plugin that uses another's definition", func(m map[string]fs.FS, _ *string) {
			m[betaPath].(fstest.MapFS)["schema/body.cue"].Data = []byte("package schema\n\nimport alpha \"" + alphaPath + "/schema\"\n\n#Beta: alpha.#Alpha\n")
		}, []string{"#Alpha", betaPath + "/schema/body.cue:5:8"}},
		{"a supplied contract module", func(m map[string]fs.FS, _ *string) { m[specModulePath] = m[alphaPath] }, []string{specModulePath, "contract module"}},
		{"a placeholder left", func(_ map[string]fs.FS, d *string) {
			*d = strings.Replace(*d, "#PackageManager: or", "#Other: or", 1)
		}, []string{"#PackageManager", "no shape"}},
		{"a definition of spec declared again", func(_ map[string]fs.FS, d *string) { *d += "#Duration: string\n" }, []string{"#Duration", "contract package owns"}},
		{"two modules with one suffix", func(m map[string]fs.FS, _ *string) {
			m["github.com/opencharly/plugin.beta"] = pluginTree("github.com/opencharly/plugin.beta", "v0.0.0", "#X: schema.#Name\n")
		}, []string{"plugin.beta", betaPath}},
	} {
		t.Run(c.name, func(t *testing.T) {
			trees, source := pluginTrees(), document
			c.edit(trees, &source)
			_, err := ComposeDocument(nil, source, trees)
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

// BenchmarkComposeDocument composes a document of forty plugins, about as many as a project's words come
// from.
func BenchmarkComposeDocument(b *testing.B) {
	trees, imports, nodes := map[string]fs.FS{}, "", ""
	for i := range 40 {
		word := "w" + strings.Repeat("a", i)
		name := "github.com/opencharly/plugin-" + word
		trees[name] = pluginTree(name, "v0.0.0", "#Body: {name!: schema.#Name, need?: schema.#Need}\n")
		imports += "\t_" + word + " \"" + name + "/schema\"\n"
		nodes += "\t" + word + ": {" + word + "!: _" + word + ".#Body}\n"
	}
	source := "package document\n\nimport (\n" + imports + ")\n\n#NodeAlt: {\n" + nodes + "}\n#PackageManager: string\n#DriverWord: string\n#InnerCandyName: string\n"
	for b.Loop() {
		if _, err := ComposeDocument(nil, source, trees); err != nil {
			b.Fatal(err)
		}
	}
}
