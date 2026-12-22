package schema_test

import (
	goast "go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/parser"

	"github.com/opencharly/spec/internal/schematest"
)

// TestAWordScalarTakesTheWordsOfItsTable holds each definition through which another module uses a word
// table (D-SCH-11) to the rows DESIGN.cue has for that table, and to no word of another table. DESIGN.cue
// also says which definitions these are: those that one with another owner refers to.
func TestAWordScalarTakesTheWordsOfItsTable(t *testing.T) {
	design, contract, ctx := []byte(designCue(t)), schematest.Compile(t), cuecontext.New()
	tables := map[string]map[string]bool{}
	for definition, table := range wordScalars(t, design) {
		tables[definition] = tableRows(t, "DESIGN.cue", design, table)
		if len(tables[definition]) == 0 {
			t.Fatalf("DESIGN.cue declares no %s rows, so the test would compare nothing", table)
		}
	}
	if len(tables) == 0 {
		t.Fatal("DESIGN.cue has no word scalar another module uses, so the test would compare nothing")
	}
	for definition, own := range tables {
		scalar := contract.LookupPath(cue.ParsePath(definition))
		if err := scalar.Err(); err != nil {
			t.Errorf("%s: %v", definition, err)
			continue
		}
		for _, words := range tables {
			for word := range words {
				if err := scalar.Unify(ctx.Encode(word)).Validate(cue.Concrete(true)); (err == nil) != own[word] {
					t.Errorf("%s %q: %v, want taken=%v", definition, word, err, own[word])
				}
			}
		}
	}
}

// TestWhatAPluginNamesHasAGoType holds the generated types to the names DESIGN.cue has a plugin's schema take
// from spec (D-SCH-11): a plugin's own generated code names each as `spec.<Name>`. The table of a union has
// none, because only its union is named, and neither has a placeholder, whose shape is not spec's.
func TestWhatAPluginNamesHasAGoType(t *testing.T) {
	declared, types, open := map[string]bool{}, goTypes(t), topFields(t, "placeholder.cue", nil)
	sources, err := filepath.Glob("*.cue")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range sources {
		for name := range topFields(t, path, nil) {
			declared[name] = true
		}
	}
	checked := 0
	for name := range namedByPlugins(topFields(t, "DESIGN.cue", []byte(designCue(t)))) {
		if !declared[name] || open[name] != nil || strings.HasSuffix(name, "Alt") {
			continue
		}
		checked++
		if !types[name[1:]] {
			t.Errorf("%s has no Go type", name)
		}
	}
	if checked == 0 {
		t.Fatal("no name was checked, so the test says nothing")
	}
}

// wordScalars is each `#Definition: or(_tableWord)` of DESIGN.cue that a plugin's definition refers to, with
// the name of its table. A placeholder is none: spec has its form without the words.
func wordScalars(t *testing.T, design []byte) map[string]string {
	t.Helper()
	fields, open, scalars := topFields(t, "DESIGN.cue", design), topFields(t, "placeholder.cue", nil), map[string]string{}
	for name := range namedByPlugins(fields) {
		field := fields[name]
		if field == nil || open[name] != nil {
			continue
		}
		if call, ok := field.Value.(*ast.CallExpr); ok && len(call.Args) == 1 {
			if table, ok := call.Args[0].(*ast.Ident); ok && fieldName(call.Fun.(ast.Label)) == "or" {
				scalars[name] = strings.TrimSuffix(table.Name, "Word")
			}
		}
	}
	return scalars
}

// namedByPlugins is every definition that a definition owned by a plugin refers to.
func namedByPlugins(design map[string]*ast.Field) map[string]bool {
	named := map[string]bool{}
	for _, field := range design {
		for _, attribute := range field.Attrs {
			if key, owner := attribute.Split(); key != "owner" || owner == "core" || owner == "spec" {
				continue
			}
			ast.Walk(field.Value, func(n ast.Node) bool {
				if ident, ok := n.(*ast.Ident); ok && strings.HasPrefix(ident.Name, "#") {
					named[ident.Name] = true
				}
				return true
			}, nil)
		}
	}
	return named
}

// topFields is each named field at the top of a CUE file, which is read when src is nil.
func topFields(t *testing.T, path string, src []byte) map[string]*ast.Field {
	t.Helper()
	if src == nil {
		var err error
		if src, err = os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}
	file, err := parser.ParseFile(path, src)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	out := map[string]*ast.Field{}
	for _, decl := range file.Decls {
		if field, ok := decl.(*ast.Field); ok {
			out[fieldName(field.Label)] = field
		}
	}
	return out
}

// goTypes is every type package spec declares.
func goTypes(t *testing.T) map[string]bool {
	t.Helper()
	sources, err := filepath.Glob("../spec/*.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, path := range sources {
		file, err := goparser.ParseFile(token.NewFileSet(), path, nil, goparser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if d, ok := decl.(*goast.GenDecl); ok {
				for _, s := range d.Specs {
					if s, ok := s.(*goast.TypeSpec); ok {
						out[s.Name.Name] = true
					}
				}
			}
		}
	}
	return out
}
