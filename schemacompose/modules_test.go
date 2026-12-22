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
	// document is what core derives from a registry of two plugins: alpha serves a kind and an api,
	// beta a kind. A field named like an import hides it, so the imports take names that are no word.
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
#Need: {...}
#Use: {...}
#Provide: {...}
#Step: {...}
#DeploymentStep: {...}
#BuildManager: string
_drivers: list.Concat([schema._driverWord, ["crun"]])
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

func composed(t *testing.T, source string, trees map[string]fs.FS) func(kind, node string) error {
	t.Helper()
	inst, err := ComposeDocument(nil, source, trees)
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
	validate := composed(t, document, pluginTrees())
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
		{"beta", `{beta: {wait: "5s", item: {label: "x", deep: driver: "torch"}}}`, false},
	} {
		if err := validate(c.kind, c.node); (err == nil) != c.ok {
			t.Errorf("%s: accepted=%v, want %v: %v", c.node, err == nil, c.ok, err)
		}
	}
}

// TestComposeDocumentHoldsRegisteredWords gives a plugin its own capability type and verb. Its kind asks
// for them through the placeholders, as do a candy and a request of spec, and only the words the registry
// composes are accepted.
func TestComposeDocumentHoldsRegisteredWords(t *testing.T) {
	const lampPath = "github.com/opencharly/plugin-lamp"
	validate := composed(t, `package document

import (
	_lamp "github.com/opencharly/plugin-lamp/schema"
	"github.com/opencharly/spec/schema"
)

#NodeAlt: {
	lamp: {lamp!: _lamp.#Lamp}
	candy: schema.#Candy
	request: schema.#StepInput
}
_type: lamp: _lamp.#LampType
#Need: {for t, c in _type {(t)?: {[c.key]: {c.need..., if c.lease {schema.#LeaseFields...}}}}}
#Use: {for t, c in _type {(t)?: {[c.key]: {c.use..., if c.lease {schema.#LeaseFields...}}}}}
#Provide: {for t, c in _type {(t)?: {[c.key]: c.provide}}}
_run: {run!: schema.#Text}
_check: {check!: schema.#Text, lamp!: _lamp.#LampCheck}
#Step: or([_run, _check])
#DeploymentStep: or([_run, {_check..., phase?: "deployment"}])
#BuildManager: or(["pixi"])
#PackageManager: or(["dnf"])
#DriverWord: or(schema._driverWord)
#InnerCandyName: schema.#Name
`, map[string]fs.FS{lampPath: pluginTree(lampPath, "v0.0.0", `#LampType: {key: schema.#Name, need: {watt?: int}, use: {watt?: int, default?: int}, provide: {watt!: int}, lease: true}
#LampCheck: {lit!: bool}
#Lamp: {
	need?: schema.#Need
	use?: schema.#Use
	provide?: schema.#Provide
	step?: [...schema.#Step]
	deploy?: [...schema.#DeploymentStep]
	build_with?: {[schema.#BuildManager]: schema.#Name}
}
`)})
	for _, c := range []struct {
		kind, node string
		ok         bool
	}{
		{"candy", `{description: "d", need: lamp: desk: watt: 5}`, true},
		{"candy", `{description: "d", need: gpu: nvidia: {}}`, false},
		{"candy", `{description: "d", provide: lamp: desk: watt: 5}`, true},
		{"candy", `{description: "d", step: [{check: "b", lamp: lit: true}]}`, true},
		{"candy", `{description: "d", step: [{check: "b", http: "x"}]}`, false},
		{"request", `{node: "web", step: [{check: "b", lamp: lit: true}]}`, true},
		{"request", `{node: "web", step: [{check: "b", lamp: lit: 3}]}`, false},
	} {
		if err := validate(c.kind, c.node); (err == nil) != c.ok {
			t.Errorf("%s %s: accepted=%v, want %v: %v", c.kind, c.node, err == nil, c.ok, err)
		}
	}
	for node, ok := range map[string]bool{
		`{lamp: need: lamp: desk: watt: 5}`:                                    true,
		`{lamp: need: lamp: desk: {watt: 5, exclusive: true}}`:                 true,
		`{lamp: need: lamp: desk: volt: 5}`:                                    false,
		`{lamp: need: lamp: desk: default: 5}`:                                 false,
		`{lamp: need: gpu: nvidia: {}}`:                                        false,
		`{lamp: use: lamp: desk: default: 5}`:                                  true,
		`{lamp: use: gpu: nvidia: {}}`:                                         false,
		`{lamp: provide: lamp: desk: watt: 5}`:                                 true,
		`{lamp: provide: lamp: desk: {}}`:                                      false,
		`{lamp: provide: gpu: nvidia: {}}`:                                     false,
		`{lamp: step: [{run: "a"}, {check: "b", lamp: lit: true}]}`:            true,
		`{lamp: step: [{check: "b", lamp: lit: 3}]}`:                           false,
		`{lamp: step: [{check: "b", http: "x"}]}`:                              false,
		`{lamp: step: [{check: "b", lamp: lit: true, phase: "deployment"}]}`:   false,
		`{lamp: deploy: [{check: "b", lamp: lit: true, phase: "deployment"}]}`: true,
		`{lamp: deploy: [{check: "b", http: "x"}]}`:                            false,
		`{lamp: build_with: pixi: "a"}`:                                        true,
		`{lamp: build_with: dnf: "a"}`:                                         false,
	} {
		if err := validate("lamp", node); (err == nil) != ok {
			t.Errorf("%s: accepted=%v, want %v: %v", node, err == nil, ok, err)
		}
	}
}

// TestComposeDocumentTakesTheTablesOfSpec: core composes its table from the rows spec holds and a
// plugin's own (D-PAT-2).
func TestComposeDocumentTakesTheTablesOfSpec(t *testing.T) {
	source := strings.Replace(document, "#Need: {...}", `_type: {for t, r in schema._capability {(t): {r...}}}
_type: lamp: {key: schema.#Name, need: {watt!: int}}
#Need: {for t, c in _type if c.need != _|_ {(t)?: {[c.key]: {c.need...}}}}
#NodeAlt: need: #Need`, 1)
	validate := composed(t, source, pluginTrees())
	for node, ok := range map[string]bool{
		`{gpu: nvidia: memory: "8G"}`: true,
		`{lamp: desk: watt: 5}`:       true,
		`{gpu: nvidia: watt: 5}`:      false,
		`{torch: desk: {}}`:           false,
		`{driver_api: podman: {}}`:    true,
		`{driver_api: crun: {}}`:      true,
		`{driver_api: torch: {}}`:     false,
	} {
		if err := validate("need", node); (err == nil) != ok {
			t.Errorf("%s: accepted=%v, want %v: %v", node, err == nil, ok, err)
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
	validate := composed(t, document, trees)
	if err := validate("beta", `{beta: {wait: "5s", call: word: "x_y"}}`); err != nil {
		t.Error(err)
	}
	if err := validate("beta", `{beta: {wait: "5s", call: word: "X"}}`); err == nil {
		t.Error("a message the api refuses is accepted")
	}
}

// TestComposeDocumentKeepsNamesApart composes modules whose names meet: in the names of the modules, in a
// field further inside that repeats an imported name, and in a file that is no part of the package.
func TestComposeDocumentKeepsNamesApart(t *testing.T) {
	trees := pluginTrees()
	alpha := trees[alphaPath].(fstest.MapFS)
	alpha["schema/plain.cue"] = &fstest.MapFile{Data: []byte("@go(params)\n\npackage schema\n\n\"kept-apart\": 1\nshared: 1\n")}
	alpha["schema/other.cue"] = &fstest.MapFile{Data: []byte("package other\n\n#Alpha: {name!: 1}\n")}
	for _, ignored := range []string{"more_test.cue", "more_tool.cue", "_more.cue", ".more.cue"} {
		alpha["schema/"+ignored] = &fstest.MapFile{Data: []byte("package schema\n\n#Alpha: {name!: 1}\n")}
	}
	trees[betaPath] = pluginTree(betaPath, "v0.0.0", `"kept-apart": 2
shared: 2
#Beta: {#PackageManager: string, #Duration: int, wait!: schema.#Duration, by?: {of?: schema.#PackageManager}}
`)
	source := document
	for kind, name := range map[string]string{"dot": "github.com/opencharly/plugin.beta", "host": "example.com/opencharly/plugin-beta"} {
		trees[name] = pluginTree(name, "v0.0.0", "#Beta: {"+kind+"!: schema.#Name}\n")
		source = strings.Replace(source, "import (\n", "import (\n\t_"+kind+" \""+name+"/schema\"\n", 1)
		source = strings.Replace(source, "#NodeAlt: {\n", "#NodeAlt: {\n\t"+kind+": {"+kind+"!: _"+kind+".#Beta}\n", 1)
	}
	validate := composed(t, source, trees)
	for _, kind := range []string{"dot", "host"} {
		if err := validate(kind, "{"+kind+": "+kind+": \"web\"}"); err != nil {
			t.Error(err)
		}
	}
	for node, ok := range map[string]bool{
		`{beta: {wait: "5s", by: of: "dnf"}}`: true,
		`{beta: {wait: "5s", by: of: "zzz"}}`: false,
		`{beta: {wait: 5}}`:                   false,
	} {
		if err := validate("beta", node); (err == nil) != ok {
			t.Errorf("%s: accepted=%v, want %v: %v", node, err == nil, ok, err)
		}
	}
	if err := validate("alpha", `{alpha: {name: "web"}}`); err != nil {
		t.Error(err)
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
		{"an imported module not supplied", func(m map[string]fs.FS, _ *string) { delete(m, betaPath) }, []string{betaPath, "document.cue:7:2"}},
		{"a tree without a module", func(m map[string]fs.FS, _ *string) { delete(m[betaPath].(fstest.MapFS), "cue.mod/module.cue") }, []string{betaPath, "cue.mod/module.cue"}},
		{"a tree without a schema", func(m map[string]fs.FS, _ *string) { delete(m[betaPath].(fstest.MapFS), "schema/body.cue") }, []string{betaPath, "holds no CUE file"}},
		{"another module's tree", func(m map[string]fs.FS, _ *string) { m[betaPath] = m[alphaPath] }, []string{betaPath, alphaPath}},
		{"a definition spec lacks", func(m map[string]fs.FS, _ *string) { body(m, "#Beta: {wait!: schema.#NoSuch}\n") }, []string{"#NoSuch", betaPath + "/schema/body.cue:5:16"}},
		{"a hidden field of spec", func(m map[string]fs.FS, _ *string) { body(m, "#Beta: {wait!: or(schema._venueWord)}\n") }, []string{"_venueWord", "no definition", betaPath}},
		{"a hidden field of a plugin", func(_ map[string]fs.FS, d *string) { *d += "#X: _alpha._plain\n" }, []string{"_plain", "no definition", "document.cue:25:5"}},
		{"a plugin that uses another's definition", func(m map[string]fs.FS, _ *string) {
			m[betaPath].(fstest.MapFS)["schema/body.cue"].Data = []byte("package schema\n\nimport alpha \"" + alphaPath + "/schema\"\n\n#Beta: alpha.#Alpha\n")
		}, []string{"#Alpha", betaPath + "/schema/body.cue:5:8"}},
		{"a supplied contract module", func(m map[string]fs.FS, _ *string) { m[specModulePath] = m[alphaPath] }, []string{specModulePath, "contract module"}},
		{"a placeholder left", func(_ map[string]fs.FS, d *string) {
			*d = strings.Replace(*d, "#PackageManager: or", "#Other: or", 1)
		}, []string{"#PackageManager", "no shape"}},
		{"a definition of spec declared again", func(_ map[string]fs.FS, d *string) { *d += "#Duration: string\n" }, []string{"#Duration", "contract package owns"}},
		{"a definition of spec named without an import", func(m map[string]fs.FS, _ *string) { body(m, "#Beta: {wait!: #Duration, n?: schema.#Name}\n") }, []string{"#Duration", betaPath + "/schema/body.cue:5:16"}},
		{"a top-level pattern", func(m map[string]fs.FS, _ *string) { body(m, "[string]: schema.#Name\n#Beta: {}\n") }, []string{"top level", betaPath + "/schema/body.cue:5:1"}},
		{"a top-level embedding", func(m map[string]fs.FS, _ *string) { body(m, "{#Beta: {wait!: schema.#Duration}}\n") }, []string{"top level", betaPath + "/schema/body.cue:5:1"}},
		{"a file selected by a tag", func(m map[string]fs.FS, _ *string) {
			m[betaPath].(fstest.MapFS)["schema/tag.cue"] = &fstest.MapFile{Data: []byte("@if(x)\n\npackage schema\n")}
		}, []string{"@if", betaPath + "/schema/tag.cue:1:1"}},
		{"a file that is no CUE", func(m map[string]fs.FS, _ *string) { body(m, "#Beta: {\n") }, []string{betaPath + "/schema/body.cue:"}},
		{"a package used as a value", func(m map[string]fs.FS, _ *string) { body(m, "let s = schema\n#Beta: {wait!: s.#Duration}\n") }, []string{"no value", betaPath + "/schema/body.cue:5:9"}},
		{"a field of a package", func(m map[string]fs.FS, d *string) {
			m[alphaPath].(fstest.MapFS)["schema/plain.cue"] = &fstest.MapFile{Data: []byte("package schema\n\n\"kept-apart\": 1\n")}
			*d += "#X: _alpha.\"kept-apart\"\n"
		}, []string{"kept-apart", "no definition", "document.cue:25:5"}},
		{"another package of a module", func(_ map[string]fs.FS, d *string) {
			*d = strings.Replace(*d, "plugin-beta/schema\"", "plugin-beta/schema:other\"", 1)
		}, []string{"schema:other", "document.cue:7:2"}},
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

// BenchmarkComposeDocument composes a document of forty plugins.
func BenchmarkComposeDocument(b *testing.B) {
	trees, imports, nodes := map[string]fs.FS{}, "", ""
	for i := range 40 {
		word := "w" + strings.Repeat("a", i)
		name := "github.com/opencharly/plugin-" + word
		trees[name] = pluginTree(name, "v0.0.0", "#Body: {name!: schema.#Name, need?: schema.#Need}\n")
		imports += "\t_" + word + " \"" + name + "/schema\"\n"
		nodes += "\t" + word + ": {" + word + "!: _" + word + ".#Body}\n"
	}
	source := "package document\n\nimport (\n" + imports + ")\n\n#NodeAlt: {\n" + nodes + "}\n#PackageManager: string\n#DriverWord: string\n#InnerCandyName: string\n#Need: {...}\n#Use: {...}\n#Provide: {...}\n#Step: {...}\n#DeploymentStep: {...}\n#BuildManager: string\n"
	for b.Loop() {
		if _, err := ComposeDocument(nil, source, trees); err != nil {
			b.Fatal(err)
		}
	}
}

// TestTheTargetOfACheckIsAReference: core links the node a check runs on by the kinds its attribute lists
// (S9, D-VAL-2), so the attribute reaches the composed instance.
func TestTheTargetOfACheckIsAReference(t *testing.T) {
	instance, err := ComposeDocument(nil, document, pluginTrees())
	if err != nil {
		t.Fatal(err)
	}
	arms := instance.Value.LookupPath(cue.ParsePath("#CheckOnAlt.node"))
	if got := arms.LookupPath(cue.MakePath(cue.Str("node").Required())).Attribute("ref"); got.Contents() != "box, pod, vm, local, kubernetes" {
		t.Errorf("@ref(%s): %v", got.Contents(), got.Err())
	}
}

// TestTheShapesOfSpecTakeTheWordsOfTheScope: a shape spec keeps takes a driver and a package manager that
// only the scope has, and refuses one that nothing serves (D-SCH-12).
func TestTheShapesOfSpecTakeTheWordsOfTheScope(t *testing.T) {
	instance, err := ComposeDocument(nil, strings.Replace(document, `"pacman"`, `"xbps"`, 1), pluginTrees())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		shape, value string
		ok           bool
	}{
		{"#SubsystemRow", `{default: "crun"}`, true},
		{"#SubsystemRow", `{default: "torch"}`, false},
		{"#Os", `{package_manager: "xbps"}`, true},
		{"#Os", `{package_manager: "apt"}`, false},
		{"#Os", `{format: xbps: {}}`, true},
		{"#Os", `{format: apt: {}}`, false},
	} {
		err := instance.Value.LookupPath(cue.ParsePath(c.shape)).Unify(instance.Ctx.CompileString(c.value)).Validate()
		if (err == nil) != c.ok {
			t.Errorf("%s %s: accepted=%v, want %v: %v", c.shape, c.value, err == nil, c.ok, err)
		}
	}
}
