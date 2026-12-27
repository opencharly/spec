package schema_test

import "testing"

// TestVerbIsExactlyOne: a verb is one fact or protocol verb with its own body
// (D-VERB-6), a fact verb observes an artifact by default and a protocol verb a
// deployment (D-VERB-7).
func TestVerbIsExactlyOne(t *testing.T) {
	for _, ok := range []string{
		`{file: {path: "/etc/hosts"}}`,
		`{package: {name: "curl", version: {matches: "^8"}}}`,
		`{port: {port: 8080, reachable: true}, phase: "ready"}`,
		`{command: "true"}`,
		`{http: {url: "http://localhost:8080/", status: 200}}`,
		`{http: {endpoint: "web"}}`,
	} {
		if err := unifyDef(t, "#Verb", ok); err != nil {
			t.Errorf("%s was rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`{file: {path: "etc/hosts"}}`,            // an absolute path
		`{file: {path: "/a"}, command: "true"}`,  // one verb
		`{port: {port: 80, state: "listening"}}`, // no such field
		`{http: {url: "http://a/", endpoint: "web"}}`,
		`{http: {url: "http://a/"}, phase: "artifact"}`, // a protocol verb observes a deployment
		`{vnc: {}}`, // a plugin's verb is its namespace's, not a first-party one
	} {
		if err := unifyDef(t, "#Verb", bad); err == nil {
			t.Errorf("%s must be rejected", bad)
		}
	}
}

// TestAVerbOfAPluginHasNoInputHere: the module of its plugin says what `cdp`, `dbus` and `display` take (D-SCH-11). spec
// keeps the word, and that such a check observes a deployment (D-VERB-7).
func TestAVerbOfAPluginHasNoInputHere(t *testing.T) {
	for _, verb := range []string{"cdp", "dbus", "display"} {
		if err := unifyDef(t, "#Verb", `{`+verb+`: {anything: 1}, phase: "ready"}`); err != nil {
			t.Errorf("%s was rejected: %v", verb, err)
		}
		if err := unifyDef(t, "#Verb", `{`+verb+`: {anything: 1}, phase: "artifact"}`); err == nil {
			t.Errorf("a check of %s must not observe an artifact", verb)
		}
	}
}
