package spec

import (
	"encoding/json"
	"testing"
)

// wantJSON compares a decoded open value with its JSON form. A YAML decoder gives a nested map the type
// of the map around it, so the values are the same document and not the same Go types.
func wantJSON(t *testing.T, what string, got any, want string) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if string(raw) != want {
		t.Fatalf("%s = %s, want %s", what, raw, want)
	}
}
