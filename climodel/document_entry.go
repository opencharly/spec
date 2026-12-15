package climodel

import (
	"fmt"

	"cuelang.org/go/cue"
)

// DocumentEntryKind classifies a top-level key, not its value or its origin.
type DocumentEntryKind uint8

const (
	DocumentNodeEntry DocumentEntryKind = iota + 1
	DocumentDirectiveEntry
	DocumentKeeperEntry
)

// ClassifyDocumentEntry gives readers and writers the same canonical vocabulary.
// Files in a legacy shape must migrate before this classification is used to
// rewrite them. A named node still needs an independently valid kind and body.
func ClassifyDocumentEntry(name string) (DocumentEntryKind, error) {
	if err := loadGeneratedSchema(); err != nil {
		return 0, err
	}
	rules := generatedSchema.value.LookupPath(cue.ParsePath("#DocumentDirectivePolicy"))
	if !rules.Exists() {
		return 0, fmt.Errorf("canonical document directive policy is missing")
	}
	rule := rules.LookupPath(cue.MakePath(cue.Str(name)))
	if rule.Exists() {
		keep, err := rule.Bool()
		if err != nil {
			return 0, fmt.Errorf("document directive %q: %w", name, err)
		}
		if keep {
			return DocumentKeeperEntry, nil
		}
		return DocumentDirectiveEntry, nil
	}
	if err := ValidateGenerated("#TopName", name); err != nil {
		return 0, fmt.Errorf("document key %q: %w", name, err)
	}
	return DocumentNodeEntry, nil
}
