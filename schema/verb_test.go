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

// TestBrowserAndScreenChecksOnlyObserve: no operation of `cdp` or `display` changes state (D-VERB-1),
// and a `cdp` check names the endpoint of its browser (D-CAP-8).
func TestBrowserAndScreenChecksOnlyObserve(t *testing.T) {
	for _, ok := range []string{
		`{cdp: {status: {endpoint: "browser"}}}`,
		`{cdp: {tab: {endpoint: "browser"}}}`,
		`{cdp: {text: {endpoint: "browser", url: "http://127.0.0.1:8080/"}}}`,
		`{cdp: {screenshot: {endpoint: "browser"}}}`,
		`{display: {status: {}}}`,
		`{display: {screenshot: {}}}`,
		`{display: {window: {app_id: "foot"}}}`,
		`{display: {clipboard: {}}}`,
		`{display: {surface: {name: "bar"}}}`,
		`{display: {screen: {name: "eDP-1"}}}`,
	} {
		if err := unifyDefFinal(t, "#Verb", ok); err != nil {
			t.Errorf("%s was rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`{cdp: {status: {}}}`,
		`{cdp: {tab: {}}}`,
		`{cdp: {text: {url: "http://127.0.0.1:8080/"}}}`,
		`{cdp: {screenshot: {}}}`,
		`{cdp: {open: {url: "http://127.0.0.1:8080/"}}}`,
		`{cdp: {session: {action: "start"}}}`,
		`{display: {key: {key: "Return"}}}`,
		`{display: {type: {text: "echo hello"}}}`,
		`{display: {click: {x: 1, y: 1}}}`,
		`{display: {mouse: {x: 1, y: 1}}}`,
		`{display: {focus: {target: "foot"}}}`,
		`{display: {close: {target: "foot"}}}`,
		`{display: {minimize: {target: "foot"}}}`,
		`{display: {clipboard: {action: "set", text: "hello"}}}`,
		`{display: {exec: {command: "true"}}}`,
	} {
		if err := unifyDefFinal(t, "#Verb", bad); err == nil {
			t.Errorf("%s must be rejected", bad)
		}
	}
}
