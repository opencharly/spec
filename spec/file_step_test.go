package spec

import (
	"testing"

	"go.yaml.in/yaml/v4"
)

// TestFileKeepsItsScope — whose a file is survives reading and writing the entry (D-IR-8).
func TestFileKeepsItsScope(t *testing.T) {
	var file File
	if err := yaml.Unmarshal([]byte(`{content: "", scope: user}`), &file); err != nil {
		t.Fatal(err)
	}
	out, err := yaml.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	var written map[string]any
	if err := yaml.Unmarshal(out, &written); err != nil {
		t.Fatal(err)
	}
	if written["scope"] != "user" {
		t.Errorf("wrote %s, want scope: user", out)
	}
}

// TestFileStepDeclaresItsReverse — a file: entry's action declares how it is undone, or that it
// is not (D-IR-2): a placed file, link or download is removed; a directory and an extracted
// tree are left.
func TestFileStepDeclaresItsReverse(t *testing.T) {
	text := "x"
	for name, c := range map[string]struct {
		file    File
		removes bool
	}{
		"content":  {File{Content: &text}, true},
		"copy":     {File{Copy: "a"}, true},
		"link":     {File{Link: "/usr/bin/a"}, true},
		"download": {File{Download: &Download{}}, true},
		"dir":      {File{Dir: true}, false},
		"extract":  {File{Extract: &Download{}}, false},
	} {
		ops := (&FileStep{Dest: "/etc/a", File: c.file}).Reverse()
		if got := len(ops) == 1; got != c.removes {
			t.Errorf("%s: removes = %v, want %v (%v)", name, got, c.removes, ops)
		}
	}
}
