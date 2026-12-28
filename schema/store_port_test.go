package schema_test

// store_port_test.go — the host stores (store.cue):
//
//   - #StoreKey accepts the key of each row of spec's `_store` and refuses a foreign store word; the examples of the keys
//     and of the values cover exactly those rows.
//   - the HAND-WRITTEN Go wire structs (spec/union_types.go, the store section) carry exactly one field per row, so a row
//     added to `_store` without its Go arm fails here rather than decoding to nothing.
//   - #PutInput has no arm for a row a plugin never writes and requires
//     a `key` for the non-addressed stores only (content is addressed by its digest).
//   - #StoreKey, #PutInput and #DeleteInput admit exactly ONE store per message — two arms at once is refused.
//   - #ListInput and #DeleteInput name only the stores a plugin may list (`secret` and `record`).

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"cuelang.org/go/cue"

	"github.com/opencharly/spec/spec"
)

const stateKeyDoc = `{identity: "comfyui", name: "binding"}`

func TestStoreKeyAcceptsEveryRowAndRefusesOthers(t *testing.T) {
	keys := map[string]string{
		"content":        `{content: "sha256:` + strings.Repeat("a", 64) + `"}`,
		"artifact":       `{artifact: "sha256:` + strings.Repeat("a", 64) + `"}`,
		"state":          `{state: ` + stateKeyDoc + `}`,
		"secret":         `{secret: "comfy-api-token"}`,
		"config":         `{config: {}}`,
		"record":         `{record: "cursor"}`,
		"grant":          `{grant: {identity: "web.db"}}`,
		"publication":    `{publication: {identity: "web.db"}}`,
		"document":       `{document: {}}`,
		"node":           `{node: {kind: ["skill", "hook"]}}`,
		"command":        `{command: {}}`,
		"release":        `{release: "opencharly/plugin-box"}`,
		"host_path":      `{host_path: "$CHARLY_DATA_HOME/volume/shop"}`,
		"local_document": `{local_document: {}}`,
		"plugin_package": `{plugin_package: {}}`,
	}
	for name, doc := range keys {
		if err := unifyConcrete(t, "#StoreKey", doc); err != nil {
			t.Errorf("#StoreKey refused the %s arm %s: %v", name, doc, err)
		}
	}
	for name, doc := range map[string]string{
		"a foreign store word":                     `{cache: "x"}`,
		"an artifact by its directory":             `{artifact: "/var/tmp/build/image"}`,
		"two stores at once":                       `{secret: "a", config: {}}`,
		"a state key without its name":             `{state: {identity: "comfyui"}}`,
		"a grant key without its deployment":       `{grant: {}}`,
		"a grant key that names a need":            `{grant: {identity: "web", need: "gpu"}}`,
		"a publication key that names an endpoint": `{publication: {identity: "web", endpoint: "http"}}`,
		"a document key that names a file":         `{document: "charly.yml"}`,
		"a node key that names no kind":            `{node: {kind: []}}`,
		"a node key that names a kind twice":       `{node: {kind: ["skill", "skill"]}}`,
		"a node key with a namespaced kind":        `{node: {kind: ["strata.stack"]}}`,
		"a command key that names a word":          `{command: "box"}`,
		"a release of no repository name":          `{release: "plugin-box"}`,
		"a host path of another variable":          `{host_path: "$HOME/shop"}`,
		"a host path that is relative":             `{host_path: "volume/shop"}`,
		"a local document key that names a file":   `{local_document: "charly.yml"}`,
		"a plugin package key that names one":      `{plugin_package: "opencharly/plugin-vnc"}`,
	} {
		if err := unifyConcrete(t, "#StoreKey", doc); err == nil {
			t.Errorf("#StoreKey accepted %s: %s", name, doc)
		}
	}
	stores, examples := slices.Sorted(maps.Keys(servedStores(t))), slices.Sorted(maps.Keys(keys))
	if !slices.Equal(examples, stores) {
		t.Errorf("the examples are of the stores %v, and the schema has %v", examples, stores)
	}
}

func TestPutInputArms(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	writable := map[string]string{ // core gives an entry of content and of artifact its key
		"content":        `{content: "aGVsbG8="}`,
		"artifact":       `{artifact: "/var/tmp/build/image"}`,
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
		"command":        `{command: []}`,
		"grant":          `{grant: {item: [], unbound: [], unmet: []}}`,
		"publication":    `{publication: {}}`,
		"node":           `{node: {}}`,
		"release":        `{release: "v2026.356.0723"}`,
		"host_path":      `{host_path: "/x"}`,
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
		"an artifact put carrying a key (D-PROTO-22)":                     `{artifact: "/var/tmp/build/image", key: "` + digest + `"}`,
		"an artifact in a relative directory (D-PROTO-22)":                `{artifact: "build/image"}`,
		"a secret value that is not base64":                               `{secret: "not base64!", key: "x"}`,
		"a local document without the digest it was read at (D-PROTO-19)": `{local_document: {content: "e30="}, key: {}}`,
		"a local document put without its key":                            `{local_document: {content: "e30=", read: "sha256:` + strings.Repeat("a", 64) + `"}}`,
		"a local document that is not base64":                             `{local_document: {content: "{}!", read: "sha256:` + strings.Repeat("a", 64) + `"}, key: {}}`,
	} {
		if err := unifyConcrete(t, "#PutInput", doc); err == nil {
			t.Errorf("#PutInput accepted %s: %s", name, doc)
		}
	}
	for word, row := range servedStores(t) {
		if strings.Contains(row, "put : false") == (readOnly[word] == "") || (readOnly[word] == "") == (writable[word] == "") {
			t.Errorf("the store %s is %s, and no example says whether a plugin puts it", word, row)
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

// TestRealizeWireCoversEveryArm holds the Go types of what `realize` answers and of a volume's place to
// the arms of their definitions, and an answer survives the Go type field for field (D-VOL-8).
func TestRealizeWireCoversEveryArm(t *testing.T) {
	schema := compileShipped(t)
	for _, c := range []struct {
		alt string
		typ any
	}{
		{"#RealizeOutputAlt", spec.RealizeOutputWire{}},
		{"#VolumePlaceAlt", spec.VolumePlaceWire{}},
	} {
		arms, err := schema.LookupPath(cue.ParsePath(c.alt)).Fields()
		if err != nil {
			t.Fatalf("iterate %s: %v", c.alt, err)
		}
		var want []string
		for arms.Next() {
			want = append(want, arms.Selector().Unquoted())
		}
		sort.Strings(want)
		if got := jsonNames(reflect.TypeOf(c.typ)); !reflect.DeepEqual(got, want) {
			t.Errorf("%T fields = %v, want the arms %v of %s", c.typ, got, want, c.alt)
		}
	}
	for _, doc := range []string{
		`{"venue":{"access":[],"shell":{}}}`,
		`{"volume":{"directory":"/srv/shop"}}`,
		`{"volume":{"engine_volume":"charly-shop"}}`,
	} {
		var out spec.RealizeOutput
		if err := json.Unmarshal([]byte(doc), &out); err != nil {
			t.Fatal(err)
		}
		if back, err := json.Marshal(out); err != nil || string(back) != doc {
			t.Errorf("%s came back as %s (%v)", doc, back, err)
		}
	}
}

// TestCopyTypesHaveTheFieldsOfTheirDefinitions holds the hand-written Go types of a copy to the schema: the
// fields are those of the definition, and what the type writes the definition takes (D-VENUE-1).
func TestCopyTypesHaveTheFieldsOfTheirDefinitions(t *testing.T) {
	schema := compileShipped(t)
	for _, c := range []struct {
		def   string
		typ   any
		base  []string
		sends []any
	}{
		{"#CopyRequest", spec.CopyRequest{}, []string{"identity"}, []any{
			spec.CopyRequest{Identity: "web", Into: "/srv"}, spec.CopyRequest{Identity: "web", From: "/srv"}}},
		{"#CopyInput", spec.CopyInput{}, jsonNames(reflect.TypeOf(spec.NodeInput{})), []any{
			spec.CopyInput{Identity: "web", Body: spec.Opaque{}, Reference: map[string]spec.Resolved{}, Into: "/srv"},
			spec.CopyInput{Identity: "web", Body: spec.Opaque{}, Reference: map[string]spec.Resolved{}, From: "/srv"}}},
	} {
		arms, err := schema.LookupPath(cue.ParsePath("#CopyFieldsAlt")).Fields()
		if err != nil {
			t.Fatal(err)
		}
		want := append([]string{}, c.base...)
		for arms.Next() {
			want = append(want, arms.Selector().Unquoted())
		}
		sort.Strings(want)
		if got := jsonNames(reflect.TypeOf(c.typ)); !reflect.DeepEqual(got, want) {
			t.Errorf("%T has the fields %v, and %s %v", c.typ, got, c.def, want)
		}
		def := schema.LookupPath(cue.ParsePath(c.def))
		for _, v := range c.sends {
			doc, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			if err := unifiesWith(def, string(doc)); err != nil {
				t.Errorf("%s refuses what %T writes, %s: %v", c.def, v, doc, err)
			}
		}
		if doc, _ := json.Marshal(c.typ); unifiesWith(def, string(doc)) == nil {
			t.Errorf("%s takes a copy without a direction: %s", c.def, doc)
		}
	}
}
