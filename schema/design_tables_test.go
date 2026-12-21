// design_tables_test.go — every table spec ports from DESIGN.cue is compared with DESIGN.cue.
//
// The contract is `DESIGN.cue` in the umbrella repository, and spec's `schema/` is a port of it, so
// this test reads the document from there and compares each ported table row by row. A row on one
// side only is a failure, whichever side carries it.
//
// The rows come from the CUE SYNTAX of both files, not from a compiled value: the tables are hidden
// fields of a package this module does not import, and a copy of the whole document here would be a
// second statement of the contract.
package schema_test

import (
	"io"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"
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

// portedTables are the tables spec declares that DESIGN.cue also declares, each with its file.
var portedTables = map[string]string{"_capability": "capability.cue", "_deploymentKind": "deployment_kind.cue"}

func TestEveryPortedTableMatchesDesignCue(t *testing.T) {
	design := []byte(designCue(t))
	for table, path := range portedTables {
		want := tableRows(t, "DESIGN.cue", design, table)
		if len(want) == 0 {
			t.Fatalf("%s: DESIGN.cue declares no %s rows — the test would compare nothing", "DESIGN.cue", table)
		}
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
