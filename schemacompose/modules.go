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
	cueerrors "cuelang.org/go/cue/errors"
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
// shapes, and CUE refuses such a circle of imports. A plugin's names stay its own: in the instance each
// carries a suffix made from the module path. The names of spec and of source are kept, and source
// declares each placeholder of spec, whose place it takes at every depth.
//
// source and spec are one package of the instance, so source may name the tables of spec as well, such as
// `schema._capability`: core composes its own from them and from the plugins' rows (D-SCH-11). A plugin
// is a package of its own and uses only definitions.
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
	core, err := parseFile(documentFile, source)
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
	for _, name := range slices.Sorted(maps.Keys(modules)) {
		if name == specModulePath {
			return nil, fmt.Errorf("compose: %s is the contract module, which the binary links; a plugin cannot supply it", name)
		}
		p, err := pluginPackageOf(name, modules[name])
		if err != nil {
			return nil, err
		}
		packages[p.path] = p
	}
	kept := maps.Clone(contract.names)
	maps.Copy(kept, document.names)
	files := map[string]load.Source{}
	for _, p := range append([]*composedPackage{document}, slices.Collect(maps.Values(packages))...) {
		for i, f := range p.files {
			if err := p.link(f, packages, kept, p == document); err != nil {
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
	path   string // the import path, or the file name of core's file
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
		f, err := parseFile(filepath.Join(specModuleRoot, rel), spec.files[rel])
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
	p := &composedPackage{path: name + "/" + pluginSchemaDir, suffix: "_" + identifier(name), names: map[string]bool{}}
	for _, e := range entries {
		rel := path.Join(pluginSchemaDir, e.Name())
		if e.IsDir() || !importable(e.Name()) {
			continue
		}
		source, err := fs.ReadFile(tree, rel)
		if err != nil {
			return nil, fmt.Errorf("CUE module %s: %w", name, err)
		}
		f, err := parseFile(path.Join(pluginModulesRoot, name, rel), source)
		if err != nil {
			return nil, fmt.Errorf("CUE module %s: %w", name, err)
		}
		if f.PackageName() != pluginSchemaDir {
			continue
		}
		if err := checkTopLevel(f); err != nil {
			return nil, err
		}
		p.files = append(p.files, f)
		maps.Copy(p.names, declaredNames(f))
	}
	if len(p.files) == 0 {
		return nil, fmt.Errorf("CUE module %s: its %s directory holds no CUE file of package %s", name, pluginSchemaDir, pluginSchemaDir)
	}
	return p, nil
}

// importable is whether CUE takes the file of that name for a part of an imported package. A file of
// another package in the same directory is none either.
func importable(name string) bool {
	return path.Ext(name) == ".cue" && !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".") &&
		!strings.HasSuffix(name, "_test.cue") && !strings.HasSuffix(name, "_tool.cue")
}

// parseFile parses source, and names the line of what it cannot parse.
func parseFile(name string, source any) (*ast.File, error) {
	f, err := parser.ParseFile(name, source, parser.ParseComments)
	if at := cueerrors.Positions(err); len(at) > 0 {
		return nil, fmt.Errorf("%s: %w", at[0], err)
	}
	return f, err
}

// link rewrites f, a file of p, for the composed instance: its own names take p's suffix, and a name
// written through an import becomes the imported package's. kept is every name the instance has without a
// suffix; a package that does not import one cannot use it. all admits every definition of a package, and
// the tables of spec, which core's file composes from (D-PAT-2). It is core's right alone.
func (p *composedPackage) link(f *ast.File, packages map[string]*composedPackage, kept map[string]bool, all bool) error {
	var errs []error
	fail := func(n ast.Node, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", n.Pos(), fmt.Sprintf(format, args...)))
	}
	for _, id := range f.Unresolved {
		if kept[id.Name] && !p.names[id.Name] {
			fail(id, "reference %q not found: %s declares no such name, and the file does not import it", id.Name, p.path)
		}
	}
	own := topLevelReferences(f, p.names)
	imported := map[*ast.ImportSpec]*composedPackage{}
	for spec := range f.ImportSpecs() {
		target, qualifier := importedPackage(spec)
		// A package of CUE's own library has no domain in its first element.
		if first, _, _ := strings.Cut(target, "/"); !strings.Contains(first, ".") {
			continue
		}
		if imported[spec] = packages[target]; imported[spec] == nil || qualifier != pluginSchemaDir {
			fail(spec, "import %s: no module of this compose has that package", spec.Path.Value)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	p.renameQuoted(f)
	refer := references{hides: innerNames(f)}
	astutil.Apply(f, func(c astutil.Cursor) bool {
		switch n := c.Node().(type) {
		case *ast.Package, *ast.ImportDecl:
			return false
		case *ast.Ident:
			if own[n] {
				n.Name = p.local(n.Name)
			} else if spec, ok := n.Node.(*ast.ImportSpec); ok && imported[spec] != nil {
				fail(n, "the package %s is no value; name a definition of it", imported[spec].path)
			}
		case *ast.SelectorExpr:
			target, name := importedName(n, imported)
			if target == nil {
				return true
			}
			switch {
			case !target.names[name]:
				fail(n, "%s declares no %s", target.path, name)
			case !strings.HasPrefix(name, "#") && (!all || target.suffix != ""):
				fail(n, "%s of %s is no definition; another package uses only definitions", name, target.path)
			case !all && target.suffix != "" && !strings.HasSuffix(name, "Api"):
				fail(n, "%s belongs to %s; a plugin uses only the messages of another plugin's api", name, target.path)
			}
			c.Replace(refer.to(target.local(name), n))
			return false
		}
		return true
	}, nil)
	f.Decls = append(withoutImports(f.Decls, imported), refer.lets...)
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
		if field, ok := d.(*ast.Field); ok {
			if label, ok := field.Label.(*ast.Ident); ok {
				own[label] = true
			}
			fields[field.Value] = true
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

// checkTopLevel holds the top level of a plugin's file to fields and definitions with a name. A pattern
// there would reach the names of every package of the instance, and an embedding or a comprehension
// declares names the composer cannot see. An attribute that selects the file or loads another is refused
// too, because the composer reads each file as it stands.
func checkTopLevel(f *ast.File) error {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.Package, *ast.ImportDecl, *ast.LetClause, *ast.CommentGroup:
			continue
		case *ast.Field:
			if _, _, err := ast.LabelName(d.Label); err == nil {
				continue
			}
		case *ast.Attribute:
			key, _ := d.Split()
			if !slices.Contains([]string{"if", "ignore", "extern", "embed"}, key) {
				continue
			}
			return fmt.Errorf("%s: @%s has no meaning in a composed schema", d.Pos(), key)
		}
		return fmt.Errorf("%s: the top level of a plugin's schema holds named definitions and fields only", d.Pos())
	}
	return nil
}

// renameQuoted gives the top-level fields of f with a quoted name p's suffix. An importer never names
// one, because it uses only definitions.
func (p *composedPackage) renameQuoted(f *ast.File) {
	for _, d := range f.Decls {
		if field, ok := d.(*ast.Field); ok {
			if label, ok := field.Label.(*ast.BasicLit); ok {
				if name, _, err := ast.LabelName(label); err == nil {
					field.Label = &ast.BasicLit{ValuePos: label.ValuePos, Kind: label.Kind, Value: literal.Label.Quote(p.local(name))}
				}
			}
		}
	}
}

// references writes the references of one file to names of the instance.
type references struct {
	hides map[string]bool // every name the file declares, but for its top-level fields
	lets  []ast.Decl
}

// to is a reference to name that stands where at does. Where a field further inside the file could hide
// the name, it goes through a `let` of the file, which nothing hides.
func (r *references) to(name string, at ast.Node) ast.Expr {
	if !r.hides[name] {
		return &ast.Ident{NamePos: at.Pos(), Name: name}
	}
	alias := fmt.Sprintf("_imported$%d", len(r.lets))
	r.lets = append(r.lets, &ast.LetClause{Ident: ast.NewIdent(alias), Expr: ast.NewIdent(name)})
	return &ast.Ident{NamePos: at.Pos(), Name: alias}
}

// innerNames is every name f declares other than its top-level fields, each of which would hide the same
// name of the package.
func innerNames(f *ast.File) map[string]bool {
	names := map[string]bool{}
	add := func(ids ...*ast.Ident) {
		for _, id := range ids {
			if id != nil {
				names[id.Name] = true
			}
		}
	}
	for _, d := range f.Decls {
		ast.Walk(d, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Field:
				if label, ok := n.Label.(*ast.Ident); ok && ast.Node(n) != ast.Node(d) {
					add(label)
				}
				if n.Alias != nil {
					add(n.Alias.Label, n.Alias.Field)
				}
			case *ast.Alias:
				add(n.Ident)
			case *ast.LetClause:
				add(n.Ident)
			case *ast.ForClause:
				add(n.Key, n.Value)
			}
			return true
		}, nil)
	}
	return names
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

// importedPackage is the path an import names, without the major version CUE lets it carry, and the name
// of the package it means there.
func importedPackage(spec *ast.ImportSpec) (target, qualifier string) {
	quoted, err := literal.Unquote(spec.Path.Value)
	if err != nil {
		return spec.Path.Value, ""
	}
	p := ast.ParseImportPath(quoted)
	return p.Path, p.Qualifier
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

// identifier writes a path as a part of an identifier, a different one for every path.
func identifier(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r == '/':
			b.WriteByte('_')
		default:
			fmt.Fprintf(&b, "$%x$", r)
		}
	}
	return b.String()
}
