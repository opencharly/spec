package schemacompose

// compose.go — THE one compose for a plugin's served schema (opencharly/sdk#490).
//
// IT LIVES IN THE CONTRACT MODULE, not in the plugin SDK, and that placement is decided
// by a rule rather than by taste: charly core may import `github.com/opencharly/spec` and
// may NOT import `github.com/opencharly/sdk` (charly's import-purity gate, "the sdk
// mechanism kits + the sdk root plugin-authoring package are for PLUGINS to import, never
// the host"), while the sdk and every plugin import this module. Both halves of the
// contract — the serve side and the host gate — must judge the same schema with the same
// code, so the ONE composer has to live where both of them may reach it. This module also
// already owns the family it belongs to: schemaconcat (the concatenation contract),
// schemaparams (the generation pipeline), cuetoolchain (the pinned authoring CLI), and the
// embedded schema source plus the module declaration (`schema.FS`, `FS`).
//
// A plugin's served schema used to be TEXT all the way down: `CompileString` on the
// concatenated `schema/*.cue` body, in a context with no CUE module in scope. That made
// a plugin unable to say what the whole cutover exists for — `import
// "github.com/opencharly/spec/schema"` — because every compile site refused the import
// before resolution was attempted ("package imported but not defined", or, for the host's
// N-units-joined path, "expected label or ':'" from N import clauses landing in one file).
//
// It composes the schema the way the rest of the cutover already composes the base
// document schema (charly core's cue_schema.go): as ONE CUE MODULE INSTANCE, evaluated
// under a declared `language.version`, instead of as a package-less compilation unit. The
// module is the plugin's own and the dependency is `github.com/opencharly/spec`, served
// OFFLINE out of the spec Go module's embedded CUE module — no network, no module cache,
// no `cue.mod/pkg` vendoring, and no local `replace` (which the pinned modfile schema does
// not have).
//
// THREE entry points, ONE compose. `ServedSchema` composes the plugin's schema FS,
// `ServedText` composes the package-less body of the plugin's schema, and
// `ComposeText` hands the same loaded instance to the Go projection (`schemaparams`), so a
// plugin's params are generated from the schema text both halves of the contract judge.
// All three funnel into composeServedBody, so the two halves of the contract judge the same
// schema with the same code — which is the property sdk#490 asks for: a builtin and an
// out-of-process plugin, and the serve side and the host, agree byte for byte.
//
// THREE measured constraints decide the shape (sdk#490, measured live):
//   - the loader requires a dependency's source FS to implement `module.OSRootFS`, because
//     it maps an imported package to an absolute directory; that directory need only be a
//     NAME, since the loader reads every file through load.Config.Overlay before the disk,
//     so spec's module is served from memory at the fixed virtual root specModuleRoot, with
//     its bytes in the overlay (opencharly/spec#496: a tree materialized on disk is shared
//     host state another uid can make unreadable);
//   - `Registry.Fetch` is called with the MAJOR-SUFFIXED path (`github.com/opencharly/spec@v0`),
//     so the registry matches on the base path;
//   - the wire carries no module declaration (the proto has no field for one), so the host
//     composes under the DERIVED declaration — the same declaration a plugin that ships no
//     `cue.mod/module.cue` is composed under on the serve side. The derived declaration
//     depends only on the spec module's declared language version, which is why the two
//     entry points agree for every plugin shape.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"testing/fstest"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	"cuelang.org/go/mod/modfile"
	"cuelang.org/go/mod/module"

	specmodule "github.com/opencharly/spec"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

const (
	// specModulePath is the ONE module a plugin's schema may import offline: the contract
	// module. The registry serves exactly this path and refuses every other, so a plugin
	// that declares a dependency nobody can resolve fails loudly here instead of silently
	// resolving against a toolchain default.
	specModulePath = "github.com/opencharly/spec"

	// pluginModuleRoot is the VIRTUAL module root a package is composed at. Nothing is
	// read from the host filesystem: the `cue.mod/module.cue` and the
	// synthesized schema files arrive through load.Config.Overlay (whose entries imply their
	// parent directories), and a FIXED path — never a temp dir — keeps every CUE diagnostic
	// deterministic and free of machine-specific paths.
	pluginModuleRoot = "/opencharly/plugin-schema"

	// specModuleRoot is the VIRTUAL root the spec CUE module is served at, the same way:
	// its files reach the loader through load.Config.Overlay and nothing is written to or
	// read from the host filesystem. A materialized tree in a host directory is exactly what
	// let a tree another uid created first (0700, e.g. a root image-build step) make every
	// later compose — and charly's startup — fail (opencharly/spec#496).
	specModuleRoot = "/opencharly/spec-module"

	// pluginModuleFile is where CUE's loader requires a module declaration relative to the
	// module root, and the path a plugin's embedded FS carries it at when it ships one.
	pluginModuleFile = "cue.mod/module.cue"

	// pluginSchemaDir is the schema subdirectory inside the composed module — the same
	// "<dir>" the sdk already reads a plugin's schema from.
	pluginSchemaDir = "schema"

	// pluginPackage is the package name the synthesized schema file declares. A module
	// instance needs a package; the concatenated body is package-less by contract
	// (schemaconcat strips the clause), so the compose re-establishes it — which changes no
	// value, only the file's legality inside a package directory.
	pluginPackage = "plugin"

	// derivedPluginModulePath is the module path the DERIVED declaration names. It is internal
	// and never published or fetched; it exists so the instance HAS a module (and therefore a
	// declared language version) rather than evaluating under the toolchain's default.
	derivedPluginModulePath = "opencharly.local/plugin-schema"

	// derivedDepVersion is the version the derived declaration records for spec. It is not a
	// release selection: the registry serves the spec module the Go binary already links, so
	// the module graph is decided by the build, never by this string. The modfile schema
	// requires a version, and a pinned plugin may not name a digest here, so a zero version
	// is the honest placeholder — nothing resolves it against a registry index.
	derivedDepVersion = "v0.0.0"
)

// Instance is ONE composed CUE module instance: the context its value belongs to, the
// loader's build instance and the built value. The two halves of the contract read the
// VALUE; the Go projection reads the build instance as well, because the import graph and
// the package attributes live there and not in the value.
type Instance struct {
	Ctx   *cue.Context
	Build *build.Instance
	Value cue.Value
}

// ServedSchema composes a plugin's embedded schema as one CUE module instance: the
// concatenated `schema/*.cue` body of schemaFS under dir, evaluated inside the plugin's own
// module declaration when its FS ships `cue.mod/module.cue`, and under the derived
// declaration when it does not. ctx is the context the value is built in (a cue.Value is
// only valid inside the context that built it); nil gets a fresh one.
func ServedSchema(ctx *cue.Context, schemaFS fs.FS, dir string) (cue.Value, error) {
	body, _, err := schemaconcat.ConcatSchema(schemaFS, dir, nil)
	if err != nil {
		return cue.Value{}, fmt.Errorf("plugin schema: %w", err)
	}
	decl, err := pluginModuleDecl(schemaFS)
	if err != nil {
		return cue.Value{}, err
	}
	inst, err := composeServedBody(ctx, body, pluginPackage, decl)
	if err != nil {
		return cue.Value{}, err
	}
	return inst.Value, nil
}

// ServedText composes the package-less body of a plugin's schema — the host's half of the
// contract, and the same source the serve side concatenates. It is the SAME compose ServedSchema runs, under the
// DERIVED module declaration, because the text carries no `cue.mod/module.cue`: the host
// cannot be told the plugin's declaration, so the declaration must be one both sides can
// derive. For a plugin that ships no declaration — every plugin today — the two entry
// points are byte-for-byte the same compose.
func ServedText(ctx *cue.Context, body string) (cue.Value, error) {
	inst, err := ComposeText(ctx, body, pluginPackage)
	if err != nil {
		return cue.Value{}, err
	}
	return inst.Value, nil
}

// ComposeText composes a package-less schema body under `package pkg`, in the virtual
// plugin module, under the DERIVED declaration, with spec served by the offline registry.
// It is the same compose as ServedText and is exported for the Go projection
// (schemaparams): a plugin's params are generated from the SAME source text the two halves
// of the contract judge, which is what lets that source carry
// `import "github.com/opencharly/spec/schema"` — the import resolves against the same
// offline registry, with no published CUE module and no `cue` CLI in the loop.
func ComposeText(ctx *cue.Context, body, pkg string) (*Instance, error) {
	decl, err := derivedPluginModuleDecl()
	if err != nil {
		return nil, err
	}
	return composeServedBody(ctx, body, pkg, decl)
}

// composeServedBody is the ONE compose: the package-less schema body plus the module
// declaration it is evaluated under, loaded as ./schema out of the virtual plugin module,
// with spec served by the offline registry.
func composeServedBody(ctx *cue.Context, body, pkg string, decl []byte) (*Instance, error) {
	if ctx == nil {
		ctx = cuecontext.New()
	}
	spec, err := specModuleSource()
	if err != nil {
		return nil, err
	}
	if pkg == "" {
		return nil, fmt.Errorf("compose: the synthesized package name is empty")
	}
	files := map[string]load.Source{"plugin.cue": load.FromString("package " + pkg + "\n\n" + body)}
	return composePackage(ctx, decl, files, spec)
}

// composePackage loads files as the ./schema package of the virtual plugin module under its module
// declaration, with spec served by the offline registry, and builds it in ctx.
func composePackage(ctx *cue.Context, decl []byte, files map[string]load.Source, spec specModule) (*Instance, error) {
	overlay := map[string]load.Source{
		filepath.Join(pluginModuleRoot, filepath.FromSlash(pluginModuleFile)): load.FromBytes(decl),
	}
	for name, source := range files {
		overlay[filepath.Join(pluginModuleRoot, pluginSchemaDir, name)] = source
	}
	for rel, data := range spec.files {
		overlay[filepath.Join(specModuleRoot, rel)] = load.FromBytes(data)
	}
	instances := load.Instances([]string{"./" + pluginSchemaDir}, &load.Config{
		Dir:      pluginModuleRoot,
		Overlay:  overlay,
		Registry: specRegistry{loc: spec.loc, decl: spec.files["cue.mod/module.cue"]},
	})
	if len(instances) != 1 {
		return nil, fmt.Errorf("composing ./%s from a plugin module produced %d instances, want 1", pluginSchemaDir, len(instances))
	}
	inst := instances[0]
	if err := inst.Err; err != nil {
		return nil, err
	}
	if inst.Module == "" || inst.ModuleFile == nil {
		return nil, fmt.Errorf("the plugin's ./%s loaded OUTSIDE its CUE module (module %q): the module's language.version must govern evaluation", pluginSchemaDir, inst.Module)
	}
	v := ctx.BuildInstance(inst)
	if err := v.Err(); err != nil {
		return nil, err
	}
	return &Instance{Ctx: ctx, Build: inst, Value: v}, nil
}

// pluginModuleDecl returns the declaration a plugin's schema is composed under. A plugin
// that ships `cue.mod/module.cue` in its embedded FS declares its own module — that is the
// file the per-consumer unit adds (opencharly/opencharly#950) — and it is used verbatim
// after ONE consistency check: its declared language version must be the spec module's.
// The check exists because the host composes the same source text under the derived
// declaration (the wire carries no declaration), so a plugin evaluated under a different
// language version would be judged by two different semantics on the two sides of the
// contract.
func pluginModuleDecl(schemaFS fs.FS) ([]byte, error) {
	data, err := fs.ReadFile(schemaFS, pluginModuleFile)
	if errors.Is(err, fs.ErrNotExist) {
		return derivedPluginModuleDecl()
	}
	if err != nil {
		return nil, fmt.Errorf("plugin schema FS: reading %s: %w", pluginModuleFile, err)
	}
	// ParseNonStrict is the parser the LOADER itself applies to a main module file, so a
	// declaration the loader accepts is never refused here on a formality it tolerates (a
	// dep written without its major suffix, for instance).
	mf, err := modfile.ParseNonStrict(data, pluginModuleFile)
	if err != nil {
		return nil, fmt.Errorf("plugin %s: %w", pluginModuleFile, err)
	}
	specMF, err := specModuleFile()
	if err != nil {
		return nil, err
	}
	if mf.Language == nil || mf.Language.Version != specMF.Language.Version {
		got := "<none>"
		if mf.Language != nil && mf.Language.Version != "" {
			got = mf.Language.Version
		}
		return nil, fmt.Errorf("plugin %s declares language.version %s, but the spec CUE module pins %s: the served schema is composed under the spec module's language version on BOTH sides of the contract (the wire carries no module declaration), so a plugin may not evaluate under a different one", pluginModuleFile, got, specMF.Language.Version)
	}
	return data, nil
}

// derivedPluginModuleDecl is the module declaration the compose supplies for a document
// schema, and for a plugin that ships none. It names one dependency — spec — because that is the only module the offline
// registry serves, and it pins the language version the spec module declares rather than
// the toolchain's default (a schema's `close()` + embedded-definition idiom depends on it).
//
// The dep key carries spec's major suffix (`@v0`), which is the canonical form CUE's own
// `cue mod` writes: a v0 module's key names its major, and the loader asks the registry for
// exactly that major-suffixed module.
func derivedPluginModuleDecl() ([]byte, error) {
	specMF, err := specModuleFile()
	if err != nil {
		return nil, err
	}
	return []byte(fmt.Sprintf("module: %q\n\nlanguage: {\n\tversion: %q\n}\n\ndeps: {\n\t%q: v: %q\n}\n",
		derivedPluginModulePath, specMF.Language.Version, specModulePath+"@v0", derivedDepVersion)), nil
}

// specModuleFile is the spec CUE module's own declaration, parsed from the copy its Go
// module embeds. It is the ONE source for the language version every composed plugin
// schema is evaluated under.
var specModuleFile = sync.OnceValues(func() (*modfile.File, error) {
	data, err := fs.ReadFile(specmodule.FS, pluginModuleFile)
	if err != nil {
		return nil, fmt.Errorf("reading the embedded spec CUE module declaration: %w", err)
	}
	// The spec module's declaration is authored in spec and parsed STRICTLY: a malformed
	// embedded declaration must fail loudly here, never be tolerated into a compose.
	mf, err := modfile.Parse(data, pluginModuleFile)
	if err != nil {
		return nil, fmt.Errorf("the embedded spec CUE module declaration: %w", err)
	}
	if mf.Language == nil || mf.Language.Version == "" {
		return nil, fmt.Errorf("the spec CUE module declares no language.version, so a composed plugin schema would silently evaluate under the toolchain's default semantics")
	}
	return mf, nil
})

// specRegistry is the OFFLINE module registry a plugin compose sees: it serves the spec
// module — the module the Go binary already links — and nothing else. There is no network
// call and no module-cache lookup; the whole dependency graph is the spec module, whose own
// declaration carries no deps.
type specRegistry struct {
	loc  module.SourceLoc
	decl []byte // spec's own cue.mod/module.cue
}

// Fetch returns spec's in-memory source. It matches on the BASE path because the loader
// asks with the major-suffixed path (`github.com/opencharly/spec@v0`).
func (r specRegistry) Fetch(_ context.Context, m module.Version) (module.SourceLoc, error) {
	if m.BasePath() != specModulePath {
		return module.SourceLoc{}, fmt.Errorf("no offline CUE module registry entry for %s: the compose serves %s only", m.Path(), specModulePath)
	}
	return r.loc, nil
}

// ModFile is the served module's declaration: spec's own cue.mod/module.cue, which declares
// no deps, so the module graph below it is empty.
func (r specRegistry) ModFile(_ context.Context, m module.Version) (*modfile.File, error) {
	if m.BasePath() != specModulePath {
		return nil, fmt.Errorf("no offline CUE module registry entry for %s", m.Path())
	}
	return modfile.Parse(r.decl, "cue.mod/module.cue")
}

// ModuleVersions refuses every query: a compose inside a build resolves one version — the
// one the binary links — and there is no index to list.
func (r specRegistry) ModuleVersions(_ context.Context, mpath string) ([]string, error) {
	return nil, fmt.Errorf("no version index for CUE module %q: the compose serves exactly one version of %s", mpath, specModulePath)
}

// specModule is the spec CUE module as the loader sees it: its files (paths relative to the
// module root), and the source location the offline registry returns for it.
type specModule struct {
	files map[string][]byte
	loc   module.SourceLoc
}

// specModuleSource is the spec CUE module, assembled at most once per process and shared by
// every compose.
var specModuleSource = sync.OnceValues(newSpecModule)

// newSpecModule assembles the spec CUE module — the `schema` package source and the
// `cue.mod/module.cue` declaration — from the two embedded trees the spec Go module ships,
// never from any host checkout, and serves it at the virtual specModuleRoot.
//
// The loader maps an imported package to an absolute directory, so the module FS implements
// `module.OSRootFS`; it names specModuleRoot, and the files under that root are put into the
// compose's overlay, which the loader consults before the disk. Nothing touches the host
// filesystem: there is no shared directory, no permission or ownership to collide on, no
// leftover tree, and every path in a diagnostic is the same fixed root on every machine.
func newSpecModule() (specModule, error) {
	files, err := specModuleFiles()
	if err != nil {
		return specModule{}, err
	}
	mapFS := fstest.MapFS{}
	for rel, data := range files {
		mapFS[filepath.ToSlash(rel)] = &fstest.MapFile{Data: data, Mode: 0o444}
	}
	return specModule{files: files, loc: module.SourceLoc{FS: virtualRootFS{FS: mapFS, root: specModuleRoot}, Dir: "."}}, nil
}

// virtualRootFS is an in-memory module FS that reports a fixed virtual OS root, so the
// loader can name its packages; the bytes behind that root are served by the overlay.
type virtualRootFS struct {
	fs.FS
	root string
}

// OSRoot implements module.OSRootFS.
func (v virtualRootFS) OSRoot() string { return v.root }

// specModuleFiles reads the embedded spec module into memory, keyed by its path relative to
// the module root. Both trees are
// WALKED rather than named file by file, so a file added to either side is carried without
// an edit here.
func specModuleFiles() (map[string][]byte, error) {
	files := map[string][]byte{}
	collect := func(fsys fs.FS, dir string) error {
		return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			data, err := fs.ReadFile(fsys, p)
			if err != nil {
				return err
			}
			rel := filepath.Join(dir, filepath.FromSlash(p))
			files[rel] = data
			return nil
		})
	}
	if err := collect(specmodule.FS, "."); err != nil {
		return nil, fmt.Errorf("reading the embedded spec CUE module declaration: %w", err)
	}
	if err := collect(schema.FS, pluginSchemaDir); err != nil {
		return nil, fmt.Errorf("reading the embedded spec schema: %w", err)
	}
	return files, nil
}
