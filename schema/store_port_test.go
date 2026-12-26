package schema_test

// store_port_test.go — the host stores (store.cue):
//
//   - `_store` has the rows of DESIGN.cue, field by field, and the stores the examples below stand for are taken from there.
//   - #StoreKey accepts the key of each row and refuses a foreign store word.
//   - the HAND-WRITTEN Go wire structs (spec/union_types.go, the store section) carry exactly one field per row, so a row
//     added to `_store` without its Go arm fails here rather than decoding to nothing.
//   - #PutInput has no arm for a row a plugin never writes (`config`, `document`, `release`) and requires
//     a `key` for the non-addressed stores only (content is addressed by its digest).
//   - #StoreKey, #PutInput and #DeleteInput admit exactly ONE store per message — two arms at once is refused.
//   - #ListInput and #DeleteInput name only the stores a plugin may list (`secret` and `record`).

import (
	"maps"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"

	"github.com/opencharly/spec/spec"
)

// unportedStores are the rows of DESIGN's store table that spec does not have: opencharly/spec#932, #841 and #923.
var unportedStores = []string{"artifact", "grant", "node"}

// designStores returns the rows DESIGN.cue has for the stores spec serves: the form of each field, by store.
func designStores(t *testing.T) map[string]map[string]string {
	t.Helper()
	rows := storeRows(t, "DESIGN.cue", designCue(t))
	for _, word := range unportedStores {
		if rows[word] == nil {
			t.Errorf("DESIGN.cue has no store %s, so it cannot be one that spec lacks", word)
		}
		delete(rows, word)
	}
	return rows
}

func storeRows(t *testing.T, where, src string) map[string]map[string]string {
	t.Helper()
	file, err := parser.ParseFile(where, src)
	if err != nil {
		t.Fatalf("%s: %v", where, err)
	}
	rows := map[string]map[string]string{}
	for _, decl := range file.Decls {
		table, ok := decl.(*ast.Field)
		if !ok || fieldName(table.Label) != "_store" {
			continue
		}
		for word, value := range fieldsOf(table.Value) {
			if word == "" {
				continue // the pattern every row has to hold
			}
			rows[word] = map[string]string{}
			for name, form := range fieldsOf(value) {
				text, err := format.Node(form, format.Simplify())
				if err != nil {
					t.Fatalf("%s: %v", where, err)
				}
				rows[word][name] = tokens(text)
			}
		}
	}
	if len(rows) == 0 {
		t.Fatalf("%s declares no store — the test would compare nothing", where)
	}
	return rows
}

// fieldsOf returns the fields a struct literal writes, by name.
func fieldsOf(e ast.Expr) map[string]ast.Expr {
	out := map[string]ast.Expr{}
	if s, ok := e.(*ast.StructLit); ok {
		for _, elt := range s.Elts {
			if field, ok := elt.(*ast.Field); ok {
				out[fieldName(field.Label)] = field.Value
			}
		}
	}
	return out
}

func TestEveryStoreIsDesigns(t *testing.T) {
	src, err := os.ReadFile("store.cue")
	if err != nil {
		t.Fatal(err)
	}
	got, want := storeRows(t, "store.cue", string(src)), designStores(t)
	for word, row := range want {
		if !reflect.DeepEqual(got[word], row) {
			t.Errorf("the store %s is %v, and DESIGN.cue has %v", word, got[word], row)
		}
		delete(got, word)
	}
	if len(got) > 0 {
		t.Errorf("store.cue has %v, which DESIGN.cue lacks or unportedStores names", got)
	}
}

const stateKeyDoc = `{identity: "comfyui", name: "binding"}`

func TestStoreKeyAcceptsEveryRowAndRefusesOthers(t *testing.T) {
	keys := map[string]string{
		"content":        `{content: "sha256:` + strings.Repeat("a", 64) + `"}`,
		"state":          `{state: ` + stateKeyDoc + `}`,
		"secret":         `{secret: "comfy-api-token"}`,
		"config":         `{config: {}}`,
		"record":         `{record: "cursor"}`,
		"document":       `{document: {}}`,
		"release":        `{release: "opencharly/plugin-box"}`,
		"local_document": `{local_document: {}}`,
		"plugin_package": `{plugin_package: {}}`,
	}
	for name, doc := range keys {
		if err := unifyConcrete(t, "#StoreKey", doc); err != nil {
			t.Errorf("#StoreKey refused the %s arm %s: %v", name, doc, err)
		}
	}
	for name, doc := range map[string]string{
		"a foreign store word":                   `{cache: "x"}`,
		"two stores at once":                     `{secret: "a", config: {}}`,
		"a state key without its name":           `{state: {identity: "comfyui"}}`,
		"a document key that names a file":       `{document: "charly.yml"}`,
		"a release of no repository name":        `{release: "plugin-box"}`,
		"a local document key that names a file": `{local_document: "charly.yml"}`,
		"a plugin package key that names one":    `{plugin_package: "opencharly/plugin-vnc"}`,
	} {
		if err := unifyConcrete(t, "#StoreKey", doc); err == nil {
			t.Errorf("#StoreKey accepted %s: %s", name, doc)
		}
	}
	stores, examples := slices.Sorted(maps.Keys(designStores(t))), slices.Sorted(maps.Keys(keys))
	if !slices.Equal(examples, stores) {
		t.Errorf("the examples are of the stores %v, and DESIGN.cue has %v", examples, stores)
	}
}

func TestPutInputArms(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	writable := map[string]string{ // content is addressed by its digest and has no key
		"content":        `{content: "aGVsbG8="}`,
		"state":          `{state: {port: 8189}, key: ` + stateKeyDoc + `}`,
		"secret":         `{secret: "aGVsbG8=", key: "comfy-api-token"}`,
		"record":         `{record: {at: 3}, key: "cursor"}`,
		"local_document": `{local_document: {content: "e30=", read: "` + digest + `"}, key: {}}`,
	}
	for name, doc := range writable {
		if err := unifyConcrete(t, "#PutInput", doc); err != nil {
			t.Errorf("#PutInput refused %s: %v", name, err)
		}
	}
	if err := unifyConcrete(t, "#PutInput", `{local_document: {content: "", read: "`+digest+`"}, key: {}}`); err != nil {
		t.Errorf("#PutInput refused an empty local document: %v", err)
	}
	readOnly := map[string]string{ // each value is one a get may answer
		"config":         `{config: {a: 1}}`,
		"document":       `{document: []}`,
		"release":        `{release: "v2026.356.0723"}`,
		"plugin_package": `{plugin_package: {}}`,
	}
	for name, doc := range readOnly {
		if err := unifyConcrete(t, "#StoreValue", doc); err != nil {
			t.Errorf("#StoreValue refused %s: %v", name, err)
		}
		withKey := strings.TrimSuffix(doc, "}") + `, key: {}}`
		if unifyConcrete(t, "#PutInput", doc) == nil || unifyConcrete(t, "#PutInput", withKey) == nil {
			t.Errorf("#PutInput accepted a put of %s", name)
		}
	}
	for name, doc := range map[string]string{
		"a state put without its key":                                     `{state: {port: 8189}}`,
		"a secret put without its key":                                    `{secret: "aGVsbG8="}`,
		"a content put carrying a key":                                    `{content: "aGVsbG8=", key: "x"}`,
		"a secret value that is not base64":                               `{secret: "not base64!", key: "x"}`,
		"a local document without the digest it was read at (D-PROTO-19)": `{local_document: {content: "e30="}, key: {}}`,
		"a local document put without its key":                            `{local_document: {content: "e30=", read: "sha256:` + strings.Repeat("a", 64) + `"}}`,
		"a local document that is not base64":                             `{local_document: {content: "{}!", read: "sha256:` + strings.Repeat("a", 64) + `"}, key: {}}`,
	} {
		if err := unifyConcrete(t, "#PutInput", doc); err == nil {
			t.Errorf("#PutInput accepted %s: %s", name, doc)
		}
	}
	for word, row := range designStores(t) {
		if row["put"] == "false" && readOnly[word] == "" || row["put"] != "false" && writable[word] == "" {
			t.Errorf("DESIGN.cue has put: %q for the store %s, and no example says so", row["put"], word)
		}
	}
}

// D-PROTO-20: a plugin lists and deletes in the stores secret and record, and in no other.
func TestListAndDeleteReachTheStoresThatSaySo(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	for def, docs := range map[string]map[string]bool{
		"#ListInput": {
			`{store: "secret"}`: true, `{store: "record"}`: true,
			`{store: "state"}`: false, `{store: "content"}`: false, `{store: "local_document"}`: false,
			`{}`: false, `{store: "record", key: "x"}`: false,
		},
		"#DeleteInput": {
			`{secret: "openai-key"}`: true, `{record: "cursor"}`: true,
			`{state: ` + stateKeyDoc + `}`: false, `{content: "` + digest + `"}`: false, `{config: {}}`: false,
			`{}`: false, `{secret: "a", record: "b"}`: false, `{secret: "a", value: "aGk="}`: false,
		},
		"#NameList": {
			`{name: []}`: true, `{name: ["a", "b"]}`: true,
			`{name: ["a", "a"]}`: false, `{name: ["Not A Name"]}`: false, `{name: ["a"], value: ["aGk="]}`: false,
		},
		"#EnumerateInput": {`{}`: true, `{prefix: "a"}`: false},
	} {
		for doc, accepted := range docs {
			if err := unifyConcrete(t, def, doc); (err == nil) != accepted {
				t.Errorf("%s of %s: %v, want accepted = %v", def, doc, err, accepted)
			}
		}
	}
}

func TestStateCommit(t *testing.T) {
	commit := `{identity: "comfyui", revision: "sha256:` + strings.Repeat("b", 64) + `", record: [{name: "binding", value: {binding: [{env: {value: "http://ollama"}, name: "OLLAMA_HOST"}]}}]}`
	if err := unifyConcrete(t, "#CommitInput", commit); err != nil {
		t.Errorf("#CommitInput refused a binding commit: %v", err)
	}
	if err := unifyConcrete(t, "#CommitInput", `{identity: "comfyui", record: []}`); err == nil {
		t.Error("#CommitInput accepted a commit without the revision it guards on (D-DEP-4)")
	}
}

// TestStoreWireCoversEveryStore is the control spec/union_types.go's store section names: the Go wire
// structs carry exactly the `_store` rows (StoreKeyWire, StoreValueWire), PutInputWire exactly the
// rows a plugin may put plus the key, and DeleteInputWire exactly the rows it may list.
func TestStoreWireCoversEveryStore(t *testing.T) {
	v := compileShipped(t)
	rows, putRows, listRows := []string{}, []string{}, []string{}
	var store cue.Value
	top, err := v.Fields(cue.Hidden(true))
	if err != nil {
		t.Fatalf("iterate the schema: %v", err)
	}
	for top.Next() {
		if top.Selector().String() == "_store" {
			store = top.Value()
		}
	}
	if !store.Exists() {
		t.Fatal("_store does not resolve in the shipped schema")
	}
	it, err := store.Fields()
	if err != nil {
		t.Fatalf("iterate _store: %v", err)
	}
	for it.Next() {
		w := it.Selector().Unquoted()
		rows = append(rows, w)
		if p, _ := it.Value().LookupPath(cue.ParsePath("put")).Bool(); p {
			putRows = append(putRows, w)
		}
		if l, _ := it.Value().LookupPath(cue.ParsePath("list")).Bool(); l {
			listRows = append(listRows, w)
		}
	}
	sort.Strings(rows)
	sort.Strings(putRows)
	for _, c := range []struct {
		typ  any
		want []string
	}{
		{spec.StoreKeyWire{}, rows},
		{spec.StoreValueWire{}, rows},
		{spec.PutInputWire{}, append(append([]string{}, putRows...), "key")},
		{spec.DeleteInputWire{}, listRows},
	} {
		got := jsonNames(reflect.TypeOf(c.typ))
		want := append([]string{}, c.want...)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%T fields = %v, want %v", c.typ, got, want)
		}
	}
}

func jsonNames(rt reflect.Type) []string {
	var out []string
	for i := 0; i < rt.NumField(); i++ {
		tag := rt.Field(i).Tag.Get("json")
		out = append(out, strings.Split(tag, ",")[0])
	}
	sort.Strings(out)
	return out
}

// TestStreamWireCoversEveryArm holds the Go type of a #Stream message to the arms of the definition.
func TestStreamWireCoversEveryArm(t *testing.T) {
	arms, err := compileShipped(t).LookupPath(cue.ParsePath("#StreamAlt")).Fields()
	if err != nil {
		t.Fatalf("iterate #StreamAlt: %v", err)
	}
	var want []string
	for arms.Next() {
		want = append(want, arms.Selector().Unquoted())
	}
	sort.Strings(want)
	if got := jsonNames(reflect.TypeOf(spec.StreamWire{})); len(want) != 3 || !reflect.DeepEqual(got, want) {
		t.Errorf("StreamWire has the fields %v, and #Stream the arms %v", got, want)
	}
}
