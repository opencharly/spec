package schema_test

import (
	"fmt"
	"testing"
)

// TestAnAccountIsNeitherAnOptionNorAVariable: every field that names an account takes the form its system gave it, and
// refuses what a command would read as an option, a `${NAME}`, a separator or a second line (D-NAME-2).
func TestAnAccountIsNeitherAnOptionNorAVariable(t *testing.T) {
	for def, doc := range map[string]string{
		"#StepFields":    `{run_as: %q}`,
		"#FileFields":    `{owner: %q}`,
		"#ActionCommand": `{command: "id", guard: {creates: "/x"}, run_as: %q}`,
		"#CheckInput":    `{config: {command: "id"}, venue: {shell: {}, access: ["exec"]}, phase: "artifact", run_as: %q}`,
		"#ExecInput":     `{command: ["id"], run_as: %q}`,
		"#VenueSsh":      `{host: "lab", user: %q}`,
		"#Pull":          `{command: "id", guard: {creates: "/x"}, run_as: %q}`,
	} {
		for name, valid := range map[string]bool{
			"app": true, "_apt": true, "systemd-network": true, "anna@corp.example": true, "0": true,
			"": false, "-R": false, "${USER}": false, "a b": false, "a:b": false, "a\nUser=root": false,
		} {
			if err := unifyConcrete(t, def, fmt.Sprintf(doc, name)); (err == nil) != valid {
				t.Errorf("%s with the account %q: %v, want valid %t", def, name, err, valid)
			}
		}
	}
}

// TestACheckNamesAThingAsItsSystemDoes: a user, a group, a service, an interface, the owner of a file and a tool of an
// MCP server have the name another system gave them, which is any text that is not empty (D-NAME-2, D-VERB-11).
func TestACheckNamesAThingAsItsSystemDoes(t *testing.T) {
	for doc, name := range map[string]string{
		`{user: {name: %q}}`:                             "_apt",
		`{user: {name: "app", group: [%q]}}`:             "_ssh",
		`{user: {name: "app", not_group: [%q]}}`:         "_ssh",
		`{group: {name: %q}}`:                            "_ssh",
		`{group: {name: "app", user: [%q]}}`:             "_apt",
		`{service: {name: %q}}`:                          "getty@tty1",
		`{service: {name: "a", ignore: [%q]}}`:           "getty@tty1",
		`{interface: {name: %q}}`:                        "eth0.10",
		`{file: {path: "/x", owner: %q}}`:                "_apt",
		`{file: {path: "/x", group_of: %q}}`:             "_ssh",
		`{mcp: {tool: {endpoint: "toolkit", name: %q}}}`: "read_file",
		`{mcp: {call: {endpoint: "toolkit", tool: %q}}}`: "box.list.boxes",
	} {
		if err := unifyConcrete(t, "#Verb", fmt.Sprintf(doc, name)); err != nil {
			t.Errorf("%s of %s was refused: %v", name, doc, err)
		}
		if err := unifyConcrete(t, "#Verb", fmt.Sprintf(doc, "")); err == nil {
			t.Errorf("an empty name in %s was accepted", doc)
		}
	}
	for doc, valid := range map[string]bool{
		`{user: {name: "root", uid: 0, gid: 0}}`: true,
		`{group: {name: "root", gid: 0}}`:        true,
		`{user: {name: "root", uid: -1}}`:        false,
		`{group: {name: "root", gid: -1}}`:       false,
	} {
		if err := unifyConcrete(t, "#Verb", doc); (err == nil) != valid {
			t.Errorf("%s: %v, want valid %t", doc, err, valid)
		}
	}
}

// TestAPublicationIsAnAddressPerEndpoint holds the value of the `publication` store: each published endpoint by its
// name, with the host and the port it is reached at (D-PUB-4).
func TestAPublicationIsAnAddressPerEndpoint(t *testing.T) {
	for doc, valid := range map[string]bool{
		`{}`: true, // nothing published, or not realized
		`{web: "127.0.0.1:40123", "api-tls": "example.org:443"}`: true,
		`{web: 40123}`:               false,
		`{web: "127.0.0.1"}`:         false,
		`{Web: "127.0.0.1:40123"}`:   false,
		`{web: ["127.0.0.1:40123"]}`: false,
	} {
		if err := unifyConcrete(t, "#StoreValue", `{publication: `+doc+`}`); (err == nil) != valid {
			t.Errorf("%s: %v, want valid %t", doc, err, valid)
		}
	}
}

// TestARecorderHasASource: an instrument records what a venue gives, and no venue gives its sound (D-REC-1, D-VENUE-5).
func TestARecorderHasASource(t *testing.T) {
	for word, valid := range map[string]bool{"display": true, "console": true, "log": true, "audio": false} {
		if err := unifyConcrete(t, "#Instrument", fmt.Sprintf(`{record: %q}`, word)); (err == nil) != valid {
			t.Errorf("the recorder %s: %v, want valid %t", word, err, valid)
		}
	}
}
