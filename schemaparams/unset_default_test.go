package schemaparams

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAnUnsetFieldStandsForItsDefault: the absent field is the default (D-DEF-1), so the Go type leaves out
// what nobody set. It still sends every value the schema allows, `false`, `0` and `""` too.
func TestAnUnsetFieldStandsForItsDefault(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.cue"), []byte(`#M: {
	word:     *"text" | "json"
	pattern:  *"3s" | =~"^[0-9]+s$"
	count:    *120 | (int & >0)
	share:    *0.5 | (number & >0)
	put:      *true | false
	status:   *3 | int
	label:    *"none" | string
	required!: *"text" | "json"
	plain:    "text" | "json"
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := Generate(dir, "params")
	if err != nil {
		t.Fatal(err)
	}
	for field, left := range map[string]bool{
		"word": true, "pattern": true, "count": true, "share": true, // the zero value is refused
		"put": false, "status": false, "label": false, // the zero value is a value
		"required": false, "plain": false, // no field that may be absent
	} {
		tag := `json:"` + field + `"`
		if left {
			tag = `json:"` + field + `,omitempty"`
		}
		if !strings.Contains(string(src), tag) {
			t.Errorf("%s: the Go type has no %s:\n%s", field, tag, src)
		}
	}
}
