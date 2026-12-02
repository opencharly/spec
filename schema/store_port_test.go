package schema_test

// store_port_test.go — the R7 half of the host-store port (store.cue) and the binding state
// (state.cue), opencharly/spec#370 phase B1.
//
// WHAT THIS FILE PINS, and why each assertion can fail:
//
//   - the `_store` ROW SET is DESIGN.cue's (content, state, secret, config), checked through the
//     contract's behaviour: #StoreKey accepts each row's key arm and refuses a foreign store word.
//   - the HAND-WRITTEN Go wire structs (spec/union_types.go, the store section) carry exactly one field per row, so a row
//     added to `_store` without its Go arm fails here rather than decoding to nothing.
//   - #PutInput has NO `config` arm (D-STORE-2: a plugin never writes its configuration) and requires
//     a `key` for the non-addressed stores only (content is addressed by its digest).
//   - #StoreKey and #PutInput admit exactly ONE store per message — two arms at once is refused.
//   - #BindingState is keyed type -> name -> {provided_by, binding}, and an entry without the owner's
//     handle is refused (D-CAP-4: the handle IS the binding).

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"cuelang.org/go/cue"

	"github.com/opencharly/spec/spec"
)

const stateKeyDoc = `{identity: "comfyui", name: "binding"}`

func TestStoreKeyAcceptsEveryDesignRowAndRefusesOthers(t *testing.T) {
	for name, doc := range map[string]string{
		"content": `{content: "sha256:` + strings.Repeat("a", 64) + `"}`,
		"state":   `{state: ` + stateKeyDoc + `}`,
		"secret":  `{secret: "comfy-api-token"}`,
		"config":  `{config: {}}`,
	} {
		if err := unifyConcrete(t, "#StoreKey", doc); err != nil {
			t.Errorf("#StoreKey refused the %s arm %s: %v", name, doc, err)
		}
	}
	for name, doc := range map[string]string{
		"a foreign store word":         `{cache: "x"}`,
		"two stores at once":           `{secret: "a", config: {}}`,
		"a state key without its name": `{state: {identity: "comfyui"}}`,
	} {
		if err := unifyConcrete(t, "#StoreKey", doc); err == nil {
			t.Errorf("#StoreKey accepted %s: %s", name, doc)
		}
	}
}

func TestPutInputArms(t *testing.T) {
	for name, doc := range map[string]string{
		"content (addressed, no key)": `{content: "aGVsbG8="}`,
		"state with its key":          `{state: {port: 8189}, key: ` + stateKeyDoc + `}`,
		"secret with its key":         `{secret: "aGVsbG8=", key: "comfy-api-token"}`,
	} {
		if err := unifyConcrete(t, "#PutInput", doc); err != nil {
			t.Errorf("#PutInput refused %s: %v", name, err)
		}
	}
	for name, doc := range map[string]string{
		"a config put (D-STORE-2)":          `{config: {a: 1}}`,
		"a state put without its key":       `{state: {port: 8189}}`,
		"a secret put without its key":      `{secret: "aGVsbG8="}`,
		"a content put carrying a key":      `{content: "aGVsbG8=", key: "x"}`,
		"a secret value that is not base64": `{secret: "not base64!", key: "x"}`,
	} {
		if err := unifyConcrete(t, "#PutInput", doc); err == nil {
			t.Errorf("#PutInput accepted %s: %s", name, doc)
		}
	}
}

func TestStateCommitAndBindingState(t *testing.T) {
	commit := `{identity: "comfyui", revision: "sha256:` + strings.Repeat("b", 64) + `", record: [{name: "binding", value: {env: {OPENAI_API_KEY: {provided_by: "ollama", binding: {path: "/run/charly/env.d/OPENAI_API_KEY"}}}}}]}`
	if err := unifyConcrete(t, "#StateCommitInput", commit); err != nil {
		t.Errorf("#StateCommitInput refused a binding commit: %v", err)
	}
	if err := unifyConcrete(t, "#StateCommitInput", `{identity: "comfyui", record: []}`); err == nil {
		t.Error("#StateCommitInput accepted a commit without the revision it guards on (D-DEP-4)")
	}

	state := `{env: {OPENAI_API_KEY: {provided_by: "ollama", binding: {path: "/run/charly/env.d/OPENAI_API_KEY"}}}, secret: {"comfy-api-token": {provided_by: "comfyui", binding: {dst: "/run/secrets/comfy-api-token"}}}}`
	if err := unifyConcrete(t, "#BindingState", state); err != nil {
		t.Errorf("#BindingState refused a type->name->entry record: %v", err)
	}
	for name, doc := range map[string]string{
		"an entry without the owner's handle (D-CAP-4)":   `{env: {X: {provided_by: "ollama"}}}`,
		"an entry without the provide that won (D-CAP-3)": `{env: {X: {binding: {}}}}`,
		"a type key that is not a schema word":            `{"Env": {X: {provided_by: "ollama", binding: {}}}}`,
	} {
		if err := unifyConcrete(t, "#BindingState", doc); err == nil {
			t.Errorf("#BindingState accepted %s: %s", name, doc)
		}
	}
	name := compileShipped(t).LookupPath(cue.ParsePath("#BindingStateName"))
	if s, err := name.String(); err != nil || s != "binding" {
		t.Errorf("#BindingStateName = %q (%v), want \"binding\"", s, err)
	}
}

// TestStoreWireCoversEveryStore is the control spec/union_types.go's store section names: the Go wire
// structs carry exactly the `_store` rows (StoreKeyWire, StoreValueWire), and PutInputWire exactly the
// rows a plugin may put plus the key.
func TestStoreWireCoversEveryStore(t *testing.T) {
	v := compileShipped(t)
	rows, putRows := []string{}, []string{}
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
	}
	sort.Strings(rows)
	sort.Strings(putRows)
	if want := []string{"config", "content", "secret", "state"}; !reflect.DeepEqual(rows, want) {
		t.Fatalf("_store rows = %v, want DESIGN.cue's %v", rows, want)
	}
	for _, c := range []struct {
		typ  any
		want []string
	}{
		{spec.StoreKeyWire{}, rows},
		{spec.StoreValueWire{}, rows},
		{spec.PutInputWire{}, append(append([]string{}, putRows...), "key")},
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
