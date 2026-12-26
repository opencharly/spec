package schema_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestDocumentStoreValue: what the `document` store answers (D-PROTO-17). Each accepted answer
// survives the Go type a plugin reads it with.
func TestDocumentStoreValue(t *testing.T) {
	rev := strings.Repeat("a", 40)
	for _, tc := range []struct {
		name, doc string
		want      bool
	}{
		{"a document in full", `{"document":[{"file":"charly.yml","node":[{"name":"web","kind":"pod","line":3,"column":1},{"name":"web.db","kind":"pod","line":5,"column":5},{"name":"tool","line":9,"column":1}],"reference":[{"repo":"opencharly/plugin-box","tag":"v2026.356.0723","line":2,"column":8}]}]}`, true},
		{"a reference to a rev, with an override", `{"document":[{"file":"candy/x.yml","node":[],"reference":[{"repo":"example.org/a/b","rev":"` + rev + `","override":"/src/b","line":2,"column":8}]}]}`, true},
		{"a document without a reference", `{"document":[{"file":"charly.yml","node":[],"reference":[]}]}`, true},
		{"a refused document", `{"document":[{"file":"charly.yml","node":[],"error":{"code":"invalid","message":"not YAML","position":{"file":"charly.yml","line":4}}}]}`, true},
		{"an error without a position", `{"document":[{"file":"charly.yml","node":[],"error":{"code":"unavailable","message":"no answer"}}]}`, true},
		{"no document", `{"document":[]}`, true},
		{"references of a refused document", `{"document":[{"file":"charly.yml","node":[],"reference":[],"error":{"code":"invalid","message":"not YAML"}}]}`, false},
		{"neither references nor an error", `{"document":[{"file":"charly.yml","node":[]}]}`, false},
		{"a path that leaves the project", `{"document":[{"file":"../charly.yml","node":[],"reference":[]}]}`, false},
		{"a tag and a rev", `{"document":[{"file":"charly.yml","node":[],"reference":[{"repo":"a/b","tag":"v1","rev":"` + rev + `","line":2,"column":8}]}]}`, false},
		{"a reference without a place", `{"document":[{"file":"charly.yml","node":[],"reference":[{"repo":"a/b","tag":"v1"}]}]}`, false},
		{"a column that counts from 0", `{"document":[{"file":"charly.yml","node":[{"name":"web","line":1,"column":0}],"reference":[]}]}`, false},
		{"an error code of its own", `{"document":[{"file":"charly.yml","node":[],"error":{"code":"broken","message":"x"}}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holds(t, tc.doc, tc.want)
		})
	}
}

// TestReleaseStoreValue: what the `release` store answers is a CalVer release (D-PROTO-18).
func TestReleaseStoreValue(t *testing.T) {
	holds(t, `{"release":"v2026.356.0723"}`, true)
	holds(t, `{"release":"latest"}`, false)
	holds(t, `{"release":"v0.2026356.439"}`, false)
}

// TestPluginPackageStoreValue: what the `plugin_package` store answers (D-PROTO-23).
func TestPluginPackageStoreValue(t *testing.T) {
	holds(t, `{"plugin_package":{"opencharly/plugin-candy":{"package":[]},"example.org/a/b":{"package":["tigervnc","openssh"]}}}`, true)
	holds(t, `{"plugin_package":{}}`, true)
	for name, doc := range map[string]string{
		"a plugin without its packages":  `{"plugin_package":{"opencharly/plugin-vnc":{}}}`,
		"a package twice":                `{"plugin_package":{"opencharly/plugin-vnc":{"package":["openssh","openssh"]}}}`,
		"a package of a language":        `{"plugin_package":{"opencharly/plugin-vnc":{"package":["npm:tigervnc"]}}}`,
		"a key that is no repository":    `{"plugin_package":{"vnc":{"package":[]}}}`,
		"what the host has of a package": `{"plugin_package":{"opencharly/plugin-vnc":{"package":["openssh"],"installed":true}}}`,
	} {
		t.Run(name, func(t *testing.T) { holds(t, doc, false) })
	}
}

// TestCommandStoreValue: what the `command` store answers (D-PROTO-25).
func TestCommandStoreValue(t *testing.T) {
	const row = `"word":"box","summary":"Boxes","description":"Build a box","argument":{"type":"object"},"deadline":"6h","mutates":true`
	holds(t, `{"command":[]}`, true)
	holds(t, `{"command":[{`+row+`}]}`, true)
	holds(t, `{"command":[{`+row+`,"namespace":"lab","path":"new project","place":["dir"],"rest":"tool"}]}`, true)
	holds(t, `{"command":[{"word":"box","summary":"Boxes","description":"Build a box","deadline":"6h","mutates":true}]}`, false)
	holds(t, `{"command":[{`+row+`,"path":"Build"}]}`, false)
}

// TestHostPathStoreValue: what the `host_path` store answers (D-PROTO-24).
func TestHostPathStoreValue(t *testing.T) {
	holds(t, `{"host_path":"/home/ann/.local/share/charly/volume/shop"}`, true)
	holds(t, `{"host_path":"$CHARLY_DATA_HOME/volume/shop"}`, false)
	holds(t, `{"host_path":""}`, false)
}

// holds checks a reply of `get` against #StoreValue, and an accepted one again after the Go type
// has read and written it: the same JSON, field for field.
func holds(t *testing.T, doc string, want bool) {
	t.Helper()
	if err := unifyConcrete(t, "#StoreValue", doc); (err == nil) != want {
		t.Fatalf("#StoreValue on %s: %v, want acceptance %v", doc, err, want)
	}
	if !want {
		return
	}
	var v spec.StoreValueWire
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var in, out any
	if err := json.Unmarshal([]byte(doc), &in); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("the Go type changed the answer:\n%s\n%s", doc, b)
	}
}
