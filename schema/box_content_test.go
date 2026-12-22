package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
)

// TestBoxTakesTheContentOfACandy pins D-CANDY-1 and D-CANDY-2 on the shipped contract: a box is a
// candy with `from:`, so every content field a candy takes is a field of a box, with the same shape.
func TestBoxTakesTheContentOfACandy(t *testing.T) {
	values := map[string]string{
		"package":      `["jq"]`,
		"package_repo": `{extra: {url: "https://example.org/repo"}}`,
		"file":         `{"/etc/motd": {content: "hello"}}`,
		"path_append":  `["/opt/tool/bin"]`,
		"var":          `{TOPIC: "charly"}`,
		"service":      `{web: {exec: "/usr/bin/web"}}`,
		"user":         `{web: {uid: 200}}`,
		"mount":        `{data: {path: "/srv/data"}}`,
		"export":       `{tool: {path: "/usr/bin/tool"}}`,
		"need":         `{endpoint: {db: {protocol: "http"}}}`,
		"use":          `{env: {TOPIC: {default: "charly"}}}`,
		"provide":      `{env: {TOPIC: {value: "charly"}}}`,
		"os_override":  `{ubuntu: {package: ["jq"]}}`,
	}
	content, err := compileShipped(t).LookupPath(cue.ParsePath("#Content")).Fields(cue.Optional(true))
	if err != nil {
		t.Fatal(err)
	}
	for content.Next() {
		if field := content.Selector().Unquoted(); values[field] == "" {
			t.Errorf("no case for the content field %s", field)
		}
	}
	for field, value := range values {
		for def, start := range map[string]string{"#Candy": "", "#Box": `from: "arch-image", `} {
			if err := unify(t, def, `{`+start+field+`: `+value+`}`); err != nil {
				t.Errorf("%s refused %s: %s: %v", def, field, value, err)
			}
			if err := unify(t, def, `{`+start+field+`: 7}`); err == nil {
				t.Errorf("%s accepted %s: 7", def, field)
			}
		}
	}
}

// TestBoxWritesNoAccount pins D-SCH-7: the `os` decides the user of a box, so a box names none.
func TestBoxWritesNoAccount(t *testing.T) {
	for _, account := range []string{`user: "dev"`, `uid: 1000`, `gid: 1000`, `user_policy: "adopt"`} {
		if err := unify(t, "#Box", `{from: "arch-image", `+account+`}`); err == nil {
			t.Errorf("#Box accepted %s", account)
		}
	}
}
