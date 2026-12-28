// design_tables_test.go — every table spec ports from DESIGN.cue is compared with DESIGN.cue.
//
// The contract is `DESIGN.cue` in the umbrella repository, and spec's `schema/` is a port of it, so
// these tests read the document from there and compare each ported table row by row, each operation
// table of a verb with all it reaches, and each shape of a method and of a store. A row on one side only is a failure, whichever side carries it.
//
// The rows come from the CUE SYNTAX of both files, not from a compiled value: the tables are hidden
// fields of a package this module does not import, and a copy of the whole document here would be a
// second statement of the contract.
package schema_test

import (
	"cmp"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/scanner"
	"cuelang.org/go/cue/token"

	"github.com/opencharly/spec/internal/schematest"
)

// designCueURL is the contract, read from the umbrella's default branch: DESIGN changes first and
// this module conforms (umbrella AGENTS.md, C3).
const designCueURL = "https://raw.githubusercontent.com/opencharly/opencharly/main/DESIGN.cue"

// designCue returns the text of DESIGN.cue. DESIGN_CUE names a local file for a run with no network;
// without either, the test SKIPS with its reason printed and never passes silently.
func designCue(t *testing.T) string {
	t.Helper()
	if path := os.Getenv("DESIGN_CUE"); path != "" {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("DESIGN_CUE=%s: %v", path, err)
		}
		return string(text)
	}
	resp, err := http.Get(designCueURL)
	if err != nil {
		t.Skipf("SKIP — DESIGN.cue unreachable (%v); this run says nothing about the port", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Skipf("SKIP — DESIGN.cue answered %s; this run says nothing about the port", resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Skipf("SKIP — reading DESIGN.cue: %v", err)
	}
	return string(body)
}

// tableRows returns the word rows a table declares: the labelled fields of every struct literal the
// named field holds. A row written by a `for` comprehension names no single word and is not one.
func tableRows(t *testing.T, where string, src []byte, field string) map[string]bool {
	t.Helper()
	file, err := parser.ParseFile(where, src, parser.ParseComments)
	if err != nil {
		t.Fatalf("%s: %v", where, err)
	}
	out := map[string]bool{}
	ast.Walk(file, func(n ast.Node) bool {
		fld, ok := n.(*ast.Field)
		if !ok || fieldName(fld.Label) != field {
			return true
		}
		st, ok := fld.Value.(*ast.StructLit)
		if !ok {
			return true
		}
		for _, elt := range st.Elts {
			if row, ok := elt.(*ast.Field); ok {
				if word := fieldName(row.Label); word != "" {
					out[word] = true
				}
			}
		}
		return true
	}, nil)
	return out
}

// fieldName is the literal name a field label is written as; a pattern or a comprehension names none.
func fieldName(label ast.Label) string {
	switch v := label.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.BasicLit:
		return strings.Trim(v.Value, `"`)
	}
	return ""
}

// portedTables are the tables spec declares that DESIGN.cue also declares.
var portedTables = []string{"_capability"}

func TestEveryPortedTableMatchesDesignCue(t *testing.T) {
	design := []byte(designCue(t))
	for _, table := range portedTables {
		want := tableRows(t, "DESIGN.cue", design, table)
		if len(want) == 0 {
			t.Fatalf("%s: DESIGN.cue declares no %s rows — the test would compare nothing", "DESIGN.cue", table)
		}
		path := table[1:] + ".cue" // a sibling of this test, in the schema package's directory
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		got := tableRows(t, path, src, table)
		var extra, missing []string
		for word := range got {
			if !want[word] {
				extra = append(extra, word)
			}
		}
		for word := range want {
			if !got[word] {
				missing = append(missing, word)
			}
		}
		sort.Strings(extra)
		sort.Strings(missing)
		if len(extra) > 0 {
			t.Errorf("%s declares %v, which DESIGN.cue does not", path, extra)
		}
		if len(missing) > 0 {
			t.Errorf("%s lacks %v, which DESIGN.cue declares", path, missing)
		}
	}
}

// TestTheComparisonReportsADifference is the arm the check needs to be worth running: a row injected
// on either side is reported by the comparison above.
func TestTheComparisonReportsADifference(t *testing.T) {
	design := []byte(designCue(t))
	want := tableRows(t, "DESIGN.cue", design, "_capability")
	injected := append(slices.Clone(design), []byte("\n_capability: {spike_row: {key: #Name}}\n")...)
	got := tableRows(t, "DESIGN.cue (injected)", injected, "_capability")
	if !got["spike_row"] || want["spike_row"] {
		t.Fatal("the injected row did not reach the parsed table — the comparison above proves nothing")
	}
	var reported []string
	for word := range got {
		if !want[word] {
			reported = append(reported, word)
		}
	}
	if !slices.Contains(reported, "spike_row") {
		t.Fatalf("the difference %v does not name the injected row", reported)
	}
}

// definitionForms returns the form of every field a CUE file declares at its top, by name: its tokens, without the
// commas, comments and attributes, which say nothing of what the form takes.
func definitionForms(t *testing.T, where, src string) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(where, src)
	if err != nil {
		t.Fatalf("%s: %v", where, err)
	}
	return fieldForms(t, where, file.Decls)
}

// fieldForms returns the form of every field among decls, by name.
func fieldForms(t *testing.T, where string, decls []ast.Decl) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, decl := range decls {
		if field, ok := decl.(*ast.Field); ok {
			text, err := format.Node(field.Value, format.Simplify())
			if err != nil {
				t.Fatalf("%s: %v", where, err)
			}
			out[fieldName(field.Label)] = tokens(text)
		}
	}
	return out
}

func tokens(src []byte) string {
	var s scanner.Scanner
	s.Init(token.NewFile("", -1, len(src)), src, nil, 0)
	var out []string
	for {
		_, tok, text := s.Scan()
		switch tok {
		case token.EOF:
			return strings.Join(out, " ")
		case token.COMMA, token.COMMENT, token.ATTRIBUTE:
			continue
		}
		out = append(out, cmp.Or(text, tok.String()))
	}
}

// citedName matches a definition or a hidden field where a form cites it.
var citedName = regexp.MustCompile(`[#_]\w+`)

// TestEveryCheckMatchesDesignCue holds what a check writes for each verb, named `#<Verb>Check`, the operations of a
// verb (D-VERB-4), a table named `#<Verb>CheckAlt`, and every form of verb.cue these reach, to the ones DESIGN.cue
// declares. The check of a port is not among them: its endpoint (D-VERB-10) is not in the contract yet.
func TestEveryCheckMatchesDesignCue(t *testing.T) {
	src, err := os.ReadFile("verb.cue")
	if err != nil {
		t.Fatal(err)
	}
	got, want := definitionForms(t, "verb.cue", string(src)), definitionForms(t, "DESIGN.cue", designCue(t))
	var names []string
	for name := range got {
		if name != "#PortCheck" && (strings.HasSuffix(name, "Check") || strings.HasSuffix(name, "CheckAlt")) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		t.Fatal("verb.cue declares no check — the test would compare nothing")
	}
	seen := map[string]bool{}
	for len(names) > 0 {
		name := names[0]
		names = names[1:]
		form, declared := got[name]
		if seen[name] || !declared {
			continue
		}
		seen[name] = true
		if form != want[name] {
			t.Errorf("%s is %s, and DESIGN.cue has %q", name, form, want[name])
		}
		names = append(names, citedName.FindAllString(form, -1)...)
	}
}

// rowForms returns the form of every row a CUE file gives a table, by its word. known is a word the table has, which
// tells its rows from the constraint on them.
func rowForms(t *testing.T, where, src, table, known string) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(where, src)
	if err != nil {
		t.Fatalf("%s: %v", where, err)
	}
	for _, decl := range file.Decls {
		if field, ok := decl.(*ast.Field); ok && fieldName(field.Label) == table {
			if rows, ok := field.Value.(*ast.StructLit); ok && fieldForms(t, where, rows.Elts)[known] != "" {
				return fieldForms(t, where, rows.Elts)
			}
		}
	}
	t.Fatalf("%s has no table %s with a row for `%s`", where, table, known)
	return nil
}

// storeRows returns the form of every row a CUE file gives the table of the stores, by its word.
func storeRows(t *testing.T, where, src string) map[string]string {
	t.Helper()
	return rowForms(t, where, src, "_store", "content")
}

// TestEveryMethodRowMatchesDesignCue holds the method table, which the service is rendered from, to the one of
// DESIGN.cue: the same words, and for each its role, its input, its output and whether it streams (D-PROTO-1).
func TestEveryMethodRowMatchesDesignCue(t *testing.T) {
	src, err := os.ReadFile("method_table.cue")
	if err != nil {
		t.Fatal(err)
	}
	got := rowForms(t, "method_table.cue", string(src), "method", "validate")
	want := rowForms(t, "DESIGN.cue", designCue(t), "_method", "validate")
	for word, form := range want {
		if got[word] != form {
			t.Errorf("the method %s is %q, and DESIGN.cue has %s", word, got[word], form)
		}
	}
	for word := range got {
		if want[word] == "" {
			t.Errorf("the method %s is no row of DESIGN.cue", word)
		}
	}
}

// servedStores returns the rows of store.cue.
func servedStores(t *testing.T) map[string]string {
	t.Helper()
	src, err := os.ReadFile("store.cue")
	if err != nil {
		t.Fatal(err)
	}
	return storeRows(t, "store.cue", string(src))
}

// TestEveryStoreRowMatchesDesignCue holds each store spec has to the row of DESIGN.cue: its key, its value, whether a
// plugin may put or list it, and who may ask for it (D-PROTO-13, D-ROLE-7).
func TestEveryStoreRowMatchesDesignCue(t *testing.T) {
	want := storeRows(t, "DESIGN.cue", designCue(t))
	for word, form := range servedStores(t) {
		if form != want[word] {
			t.Errorf("the store %s is %s, and DESIGN.cue has %q", word, form, want[word])
		}
	}
}

// TestEveryMethodShapeMatchesDesignCue holds each shape a row of DESIGN's method table or store table names, where spec
// declares it, every form of bind.cue, which those of `bind` and `unbind` are made of, every form of command.cue and
// load_node.cue, the registry key, every form that takes an account and the words of the recorders to the one DESIGN.cue declares
// (D-ROLE-1, D-ROLE-6, D-CAP-4, D-CLI-8, D-NAME-2, D-PROTO-21, D-REC-1).
func TestEveryMethodShapeMatchesDesignCue(t *testing.T) {
	want, got := definitionForms(t, "DESIGN.cue", designCue(t)), map[string]string{}
	files, err := filepath.Glob("*.cue")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"#Key", "#KeyWord", "#Account", "_recorder"}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		forms := definitionForms(t, file, string(src))
		maps.Copy(got, forms)
		if file == "bind.cue" || file == "command.cue" || file == "load_node.cue" {
			names = slices.AppendSeq(names, maps.Keys(forms))
		}
	}
	for name, form := range want {
		if _, declared := got[name]; declared && slices.Contains(citedName.FindAllString(form, -1), "#Account") {
			names = append(names, name)
		}
	}
	for _, table := range []string{"_method", "_store"} {
		shapes := slices.DeleteFunc(citedName.FindAllString(want[table], -1), func(name string) bool { return got[name] == "" })
		if len(shapes) == 0 {
			t.Fatalf("spec declares no shape of DESIGN's %s — the test would compare nothing", table)
		}
		names = append(names, shapes...)
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if got[name] != want[name] {
			t.Errorf("%s is %s, and DESIGN.cue has %q", name, got[name], want[name])
		}
	}
}

// TestTheComposedShapesAreDesigns holds the forms the tests put in the place of the placeholders to the
// ones DESIGN.cue declares. #InnerCandyName is not one of them: its form names the kinds and the
// fields of a candy, which their plugins declare.
func TestTheComposedShapesAreDesigns(t *testing.T) {
	want := definitionForms(t, "DESIGN.cue", designCue(t))
	composed := definitionForms(t, "schematest", schematest.Shapes)
	delete(composed, "#InnerCandyName")
	if len(composed) == 0 {
		t.Fatal("no form to compare")
	}
	for name, form := range composed {
		if form != want[name] {
			t.Errorf("%s is %s, and DESIGN.cue has %s", name, form, want[name])
		}
	}
}
