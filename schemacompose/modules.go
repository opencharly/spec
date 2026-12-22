package schemacompose

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/ast/astutil"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/load"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/mod/modfile"
)

const (
	// pluginModulesRoot is where a diagnostic places the files of a plugin's module, each at the
	// module's own path.
	pluginModulesRoot = "/opencharly/module"

	// documentFile is the name a diagnostic gives core's own file.
	documentFile = "document.cue"

	// documentPackage is the one package a composed document schema is.
	documentPackage = "document"

	// placeholderFile declares the names of spec that core gives a shape (D-SCH-12), and nothing else.
	placeholderFile = "placeholder.cue"
)

// ComposeDocument builds the document schema of one resolution scope as one CUE instance, offline. It
// holds spec, the module of every plugin of the scope, and source, the CUE file core derives from the
// registry; source imports the packages it uses. modules maps a module path to the tree of the rev its
// plugin runs at (D-SCH-8), rooted where its `cue.mod/module.cue` stands. Only that file and the `schema`
// directory are read.
//
// The packages become one, because core's shapes use the plugins' definitions and the plugins use core's
// shapes, and CUE refuses such a circle of imports. A plugin's names stay its own: `#Item` of
// `github.com/o/plugin-alpha` is `#Item_o_plugin_alpha` in the instance. The names of spec and of source
// are kept, and source declares each placeholder of spec, whose place it takes at every depth.
//
// A plugin imports spec, and of another plugin only an api's messages (D-MOD-1).
func ComposeDocument(ctx *cue.Context, source string, modules map[string]fs.FS) (*Instance, error) {
	if ctx == nil {
		ctx = cuecontext.New()
	}
	spec, err := specModuleSource()
	if err != nil {
		return nil, err
	}
	contract, placeholders, err := specPackage(spec)
	if err != nil {
		return nil, err
	}
	core, err := parser.ParseFile(documentFile, source, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	document := &composedPackage{path: documentFile, files: []*ast.File{core}, names: declaredNames(core)}
	if err := checkDocumentNames(document.names, contract.names, placeholders); err != nil {
		return nil, err
	}
	for name := range placeholders {
		contract.names[name] = true
	}
	packages := map[string]*composedPackage{contract.path: contract}
	suffixes := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(modules)) {
		if name == specModulePath {
			return nil, fmt.Errorf("compose: %s is the contract module, which the binary links; a plugin cannot supply it", name)
		}
		p, err := pluginPackageOf(name, modules[name])
		if err != nil {
			return nil, err
		}
		if other, taken := suffixes[p.suffix]; taken {
			return nil, fmt.Errorf("compose: the modules %s and %s would share the names of their definitions", other, name)
		}
		suffixes[p.suffix] = name
		packages[p.path] = p
	}
	files := map[string]load.Source{}
	for _, p := range append([]*composedPackage{document}, slices.Collect(maps.Values(packages))...) {
		for i, f := range p.files {
			if err := p.link(f, packages, p == document); err != nil {
				return nil, err
			}
			files[fmt.Sprintf("%s_%d.cue", identifier(p.path), i)] = load.FromFile(f)
		}
	}
	decl, err := derivedPluginModuleDecl()
	if err != nil {
		return nil, err
	}
	return composePackage(ctx, decl, files, spec)
}

// composedPackage is one package on its way into the composed instance.
type composedPackage struct {
	path   string // the import path
	suffix string // what sets its names apart; empty for spec and for core's file
	files  []*ast.File
	names  map[string]bool // its top-level names, as its files write them
}

// local is the name a definition of p has in the composed instance.
func (p *composedPackage) local(name string) string { return name + p.suffix }

// specPackage parses the contract package. The placeholder file is no part of it: it only names what
// core's file declares.
func specPackage(spec specModule) (p *composedPackage, placeholders map[string]bool, err error) {
	p = &composedPackage{path: specModulePath + "/" + pluginSchemaDir, names: map[string]bool{}}
	for _, rel := range slices.Sorted(maps.Keys(spec.files)) {
		if filepath.Dir(rel) != pluginSchemaDir || filepath.Ext(rel) != ".cue" {
			continue
		}
		f, err := parser.ParseFile(filepath.Join(specModuleRoot, rel), spec.files[rel], parser.ParseComments)
		if err != nil {
			return nil, nil, err
		}
		if filepath.Base(rel) == placeholderFile {
			placeholders = declaredNames(f)
			continue
		}
		p.files = append(p.files, f)
		maps.Copy(p.names, declaredNames(f))
	}
	if len(placeholders) == 0 {
		return nil, nil, fmt.Errorf("compose: the contract package declares no placeholder in %s", placeholderFile)
	}
	return p, placeholders, nil
}

// checkDocumentNames holds core's file to the names it may declare: each placeholder, and no other name
// of spec.
func checkDocumentNames(core, contract, placeholders map[string]bool) error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(placeholders)) {
		if !core[name] {
			errs = append(errs, fmt.Errorf("compose: %s is a placeholder, and the document schema gives it no shape", name))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(core)) {
		if contract[name] {
			errs = append(errs, fmt.Errorf("compose: the document schema declares %s, which the contract package owns", name))
		}
	}
	return errors.Join(errs...)
}

// pluginPackageOf parses the schema of the module name from tree and holds it to its declaration.
func pluginPackageOf(name string, tree fs.FS) (*composedPackage, error) {
	data, err := fs.ReadFile(tree, pluginModuleFile)
	if err != nil {
		return nil, fmt.Errorf("CUE module %s: %w", name, err)
	}
	decl, err := modfile.ParseNonStrict(data, pluginModuleFile)
	if err != nil {
		return nil, fmt.Errorf("CUE module %s: %w", name, err)
	}
	if got := ast.ParseImportPath(decl.Module).Path; got != name {
		return nil, fmt.Errorf("CUE module %s: its %s declares module %q", name, pluginModuleFile, got)
	}
	entries, err := fs.ReadDir(tree, pluginSchemaDir)
	if err != nil {
		return nil, fmt.Errorf("CUE module %s: %w", name, err)
	}
	_, owned, _ := strings.Cut(name, "/") // without the host
	p := &composedPackage{path: name + "/" + pluginSchemaDir, suffix: "_" + identifier(owned), names: map[string]bool{}}
	for _, e := range entries {
		rel := path.Join(pluginSchemaDir, e.Name())
		if e.IsDir() || path.Ext(rel) != ".cue" {
			continue
		}
		source, err := fs.ReadFile(tree, rel)
		if err != nil {
			return nil, fmt.Errorf("CUE module %s: %w", name, err)
		}
		f, err := parser.ParseFile(path.Join(pluginModulesRoot, name, rel), source, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("CUE module %s: %w", name, err)
		}
		p.files = append(p.files, f)
		maps.Copy(p.names, declaredNames(f))
	}
	if len(p.files) == 0 {
		return nil, fmt.Errorf("CUE module %s: its %s directory holds no CUE file", name, pluginSchemaDir)
	}
	return p, nil
}

// link rewrites f, a file of p, for the composed instance: its own names take p's suffix, and a name
// written through an import becomes the imported package's. all admits every definition of every package,
// which is core's right alone.
func (p *composedPackage) link(f *ast.File, packages map[string]*composedPackage, all bool) error {
	var errs []error
	fail := func(n ast.Node, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", n.Pos(), fmt.Sprintf(format, args...)))
	}
	own := topLevelReferences(f, p.names)
	imported := map[*ast.ImportSpec]*composedPackage{}
	for spec := range f.ImportSpecs() {
		target := importedPackage(spec)
		// A package of CUE's own library has no domain in its first element.
		if first, _, _ := strings.Cut(target, "/"); !strings.Contains(first, ".") {
			continue
		}
		if imported[spec] = packages[target]; imported[spec] == nil {
			fail(spec, "import %q: no module of this compose has that package", target)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	astutil.Apply(f, func(c astutil.Cursor) bool {
		switch n := c.Node().(type) {
		case *ast.Ident:
			if own[n] {
				n.Name = p.local(n.Name)
			}
		case *ast.SelectorExpr:
			target, name := importedName(n, imported)
			if target == nil {
				return true
			}
			switch {
			case !target.names[name]:
				fail(n, "%s declares no %s", target.path, name)
			case strings.HasPrefix(name, "_"):
				fail(n, "%s of %s is hidden from other packages", name, target.path)
			case !all && target.suffix != "" && !strings.HasSuffix(name, "Api"):
				fail(n, "%s belongs to %s; a plugin uses only the messages of another plugin's api", name, target.path)
			}
			c.Replace(&ast.Ident{NamePos: n.Pos(), Name: target.local(name)})
			return false
		}
		return true
	}, nil)
	f.Decls = withoutImports(f.Decls, imported)
	setPackage(f)
	return errors.Join(errs...)
}

// topLevelReferences is every identifier of f that means a name of its own package: the labels of its
// top-level fields and the references to them. A field further inside that repeats a name hides it, and
// the parser has already told the two apart.
func topLevelReferences(f *ast.File, names map[string]bool) map[*ast.Ident]bool {
	own := map[*ast.Ident]bool{}
	fields := map[ast.Node]bool{}
	for _, d := range f.Decls {
		field, ok := d.(*ast.Field)
		if !ok {
			continue
		}
		if label, ok := field.Label.(*ast.Ident); ok && names[label.Name] {
			own[label] = true
		}
		fields[field.Value] = true
		if alias, ok := field.Value.(*ast.Alias); ok {
			fields[alias.Expr] = true
		}
	}
	for _, id := range f.Unresolved {
		if names[id.Name] {
			own[id] = true
		}
	}
	ast.Walk(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Node != nil && fields[id.Node] {
			own[id] = names[id.Name]
		}
		return true
	}, nil)
	return own
}

// declaredNames is every name the top level of f declares for its package.
func declaredNames(f *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, d := range f.Decls {
		if field, ok := d.(*ast.Field); ok {
			if name, _, err := ast.LabelName(field.Label); err == nil {
				names[name] = true
			}
		}
	}
	return names
}

// importedName is the package and the name a selector reads through an import, or no package when it
// reads a field or a package of CUE's own library.
func importedName(sel *ast.SelectorExpr, imported map[*ast.ImportSpec]*composedPackage) (*composedPackage, string) {
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil, ""
	}
	spec, ok := x.Node.(*ast.ImportSpec)
	if !ok || imported[spec] == nil {
		return nil, ""
	}
	name, _, err := ast.LabelName(sel.Sel)
	if err != nil {
		return nil, ""
	}
	return imported[spec], name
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

// withoutImports is decls without the imports the compose has resolved. Those of CUE's own library stay.
func withoutImports(decls []ast.Decl, resolved map[*ast.ImportSpec]*composedPackage) []ast.Decl {
	kept := decls[:0:0]
	for _, d := range decls {
		if imports, ok := d.(*ast.ImportDecl); ok {
			imports.Specs = slices.DeleteFunc(imports.Specs, func(s *ast.ImportSpec) bool { return resolved[s] != nil })
			if len(imports.Specs) == 0 {
				continue
			}
		}
		kept = append(kept, d)
	}
	return kept
}

// setPackage makes f a file of the composed package.
func setPackage(f *ast.File) {
	for _, d := range f.Decls {
		if p, ok := d.(*ast.Package); ok {
			p.Name = ast.NewIdent(documentPackage)
			return
		}
	}
	f.Decls = append([]ast.Decl{&ast.Package{Name: ast.NewIdent(documentPackage)}}, f.Decls...)
}

// identifier is s with every character an identifier cannot hold replaced.
func identifier(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, s)
}
