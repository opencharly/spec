package schema_test

import (
	"strings"
	"testing"
)

func TestCandyUserDeclaration(t *testing.T) {
	for _, tt := range []struct {
		name, body, want string
	}{
		{name: "omitted", body: `{description: "tooling"}`},
		{name: "empty declaration", body: `{description: "tooling", user: {builder: {}}}`},
		{name: "all fields", body: `{description: "tooling", user: {"build-user": {uid: 1000, group: ["build", "wheel"], shell: "/bin/sh"}}}`},
		{name: "unknown field", body: `{description: "tooling", user: {builder: {home: "/tmp"}}}`, want: "field not allowed"},
		{name: "invalid name", body: `{description: "tooling", user: {"NOT A NAME": {}}}`, want: "field not allowed"},
		{name: "zero UID", body: `{description: "tooling", user: {builder: {uid: 0}}}`, want: "out of bound"},
		{name: "duplicate group", body: `{description: "tooling", user: {builder: {group: ["build", "build"]}}}`, want: "UniqueItems"},
		{name: "relative shell", body: `{description: "tooling", user: {builder: {shell: "bin/sh"}}}`, want: "out of bound"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := defShape(t, "#Candy", tt.body)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("valid candy rejected: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want candy rejection containing %q, got %v", tt.want, err)
			}
		})
	}
}
