package spec

import "testing"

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
