package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
)

// TestAWordUseCarriesItsClassWordAndLine pins DESIGN D-PLUG-4 and D-VAL-16: a parsed word is a
// kind, verb or capability-type word, written on a line of its document.
func TestAWordUseCarriesItsClassWordAndLine(t *testing.T) {
	use := compileShipped(t).LookupPath(cue.ParsePath("#ParsedProject"))
	for _, good := range []string{
		`{words: [{class: "kind", word: "candy", line: 3}]}`,
		`{words: [{class: "verb", word: "kernel_param", line: 59}, {class: "type", word: "uri", line: 1}]}`,
	} {
		if err := unifiesWith(use, good); err != nil {
			t.Errorf("#ParsedProject refused %s: %v", good, err)
		}
	}
	for _, bad := range []string{
		`{words: [{class: "command", word: "box", line: 3}]}`,
		`{words: [{class: "kind", word: "", line: 3}]}`,
		`{words: [{class: "kind", word: "candy", line: 0}]}`,
		`{words: [{class: "kind", word: "candy"}]}`,
		`{words: [{class: "verb", word: "kernel-param", line: 3}]}`,
	} {
		if err := unifiesWith(use, bad); err == nil {
			t.Errorf("#ParsedProject accepted %s", bad)
		}
	}
}
