package schemacompose

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/mod/modfile"
)

// pluginModulesRoot is the virtual directory the modules of ComposeModules are served under, each at
// its own path, so a diagnostic names the module and the file it is about.
const pluginModulesRoot = "/opencharly/module"

// specSchemaPackage is the one package of another module a plugin's schema imports (D-MOD-1).
const specSchemaPackage = specModulePath + "/" + pluginSchemaDir

// ComposeModules links source with the spec module and the given plugin modules into one CUE instance
// (D-PAT-2, D-SCH-2), offline. source is a whole CUE file, its package clause included, that imports
// the packages it uses; modules maps a module path to the tree of the rev its plugin runs at (D-SCH-8),
// rooted where its `cue.mod/module.cue` stands. Only that file and the `schema` directory are read.
//
// A plugin module imports spec and nothing else (D-MOD-1): one that imports another plugin is refused,
// also when that plugin is part of the same compose, and so is a reference to a name spec does not declare.
func ComposeModules(ctx *cue.Context, source string, modules map[string]fs.FS) (*Instance, error) {
	if ctx == nil {
		ctx = cuecontext.New()
	}
	spec, err := specModuleSource()
	if err != nil {
		return nil, err
	}
	registry := moduleRegistry{specModulePath: spec}
	for _, name := range slices.Sorted(maps.Keys(modules)) {
		if name == specModulePath {
			return nil, fmt.Errorf("compose: %s is the contract module, which the binary links; a plugin cannot supply it", name)
		}
		m, err := pluginModule(name, modules[name])
		if err != nil {
			return nil, err
		}
		registry[name] = m
	}
	decl, err := documentModuleDecl(slices.Sorted(maps.Keys(registry)))
	if err != nil {
		return nil, err
	}
	return composeInstance(ctx, decl, source, registry)
}

// pluginModule reads the module name from tree and holds it to its declaration.
func pluginModule(name string, tree fs.FS) (cueModule, error) {
	data, err := fs.ReadFile(tree, pluginModuleFile)
	if err != nil {
		return cueModule{}, fmt.Errorf("CUE module %s: %w", name, err)
	}
	decl, err := modfile.ParseNonStrict(data, pluginModuleFile)
	if err != nil {
		return cueModule{}, fmt.Errorf("CUE module %s: %w", name, err)
	}
	if got := ast.ParseImportPath(decl.Module).Path; got != name {
		return cueModule{}, fmt.Errorf("CUE module %s: its %s declares module %q", name, pluginModuleFile, got)
	}
	root := path.Join(pluginModulesRoot, name)
	files := map[string][]byte{filepath.FromSlash(pluginModuleFile): data}
	err = fs.WalkDir(tree, pluginSchemaDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".cue" {
			return err
		}
		source, err := fs.ReadFile(tree, p)
		if err != nil {
			return err
		}
		files[filepath.FromSlash(p)] = source
		return checkSpecReferences(path.Join(root, p), source)
	})
	if err != nil {
		return cueModule{}, fmt.Errorf("CUE module %s: %w", name, err)
	}
	return newCueModule(files, root), nil
}

// checkSpecReferences refuses an import of another plugin's module and a reference to a name the
// contract package does not declare for its importers. CUE reports the second only once a document
// writes the field that holds it, and a hidden field of another package only as an undefined one.
func checkSpecReferences(filename string, source []byte) error {
	file, err := parser.ParseFile(filename, source)
	if err != nil {
		return err
	}
	for spec := range file.ImportSpecs() {
		imported := importedPackage(spec)
		// A package of CUE's own library has no domain in its first element.
		first, _, _ := strings.Cut(imported, "/")
		if imported != specSchemaPackage && strings.Contains(first, ".") {
			return fmt.Errorf("%s: import %q: a plugin's schema imports %s only", spec.Pos(), imported, specSchemaPackage)
		}
	}
	declared, err := specSchemaNames()
	if err != nil {
		return err
	}
	ast.Walk(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || err != nil {
			return err == nil
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		spec, ok := pkg.Node.(*ast.ImportSpec)
		if !ok || importedPackage(spec) != specSchemaPackage {
			return true
		}
		if name, _, labelErr := ast.LabelName(sel.Sel); labelErr != nil || !declared[name] {
			err = fmt.Errorf("%s: %s.%s: %s declares no such definition", sel.Pos(), pkg.Name, name, specSchemaPackage)
		}
		return true
	}, nil)
	return err
}

// importedPackage is the path an import names, without the major version and the package name CUE lets
// it carry.
func importedPackage(spec *ast.ImportSpec) string {
	quoted, err := literal.Unquote(spec.Path.Value)
	if err != nil {
		return spec.Path.Value
	}
	return ast.ParseImportPath(quoted).Path
}

// specSchemaNames is every top-level name of the contract package an importer can read: a name that
// starts with an underscore is hidden from it.
var specSchemaNames = sync.OnceValues(func() (map[string]bool, error) {
	spec, err := specModuleSource()
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for rel, source := range spec.files {
		if filepath.Dir(rel) != pluginSchemaDir || filepath.Ext(rel) != ".cue" {
			continue
		}
		file, err := parser.ParseFile(rel, source)
		if err != nil {
			return nil, err
		}
		for _, d := range file.Decls {
			f, ok := d.(*ast.Field)
			if !ok {
				continue
			}
			if name, _, err := ast.LabelName(f.Label); err == nil && !strings.HasPrefix(name, "_") {
				names[name] = true
			}
		}
	}
	return names, nil
})

// documentModuleDecl declares the module the composed file stands in, which depends on every module of
// the compose under the language version of the spec module.
func documentModuleDecl(deps []string) ([]byte, error) {
	specMF, err := specModuleFile()
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "module: %q\nlanguage: version: %q\n", derivedPluginModulePath, specMF.Language.Version)
	for _, d := range deps {
		fmt.Fprintf(&b, "deps: %q: v: %q\n", d+"@v0", derivedDepVersion)
	}
	return []byte(b.String()), nil
}
