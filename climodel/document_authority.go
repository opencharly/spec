package climodel

import (
	"fmt"

	"cuelang.org/go/cue"
)

// ValidateRepositoryDirectives rejects keeper-only directives in one authored
// repository or imported document before merging, caching or invoking
// bootstrap. The reader supplies the original, unmerged mapping without
// CUE defaults and is responsible for rejecting ambiguous YAML. This guard
// does not parse the document, validate node bodies or change the value.
func ValidateRepositoryDirectives(raw cue.Value) error {
	if err := raw.Err(); err != nil {
		return err
	}
	if raw.IncompleteKind() != cue.StructKind {
		return fmt.Errorf("an authored document must be a mapping")
	}
	if err := loadGeneratedSchema(); err != nil {
		return err
	}
	policy := generatedSchema.value.LookupPath(cue.ParsePath("#DocumentKeeperFields"))
	var keeperOnly []string
	if err := policy.Decode(&keeperOnly); err != nil {
		return fmt.Errorf("read keeper directive policy: %w", err)
	}
	if len(keeperOnly) == 0 {
		return fmt.Errorf("keeper directive policy is empty")
	}
	for _, name := range keeperOnly {
		if raw.LookupPath(cue.MakePath(cue.Str(name))).Exists() {
			return fmt.Errorf("field %q belongs in the local document, not a repository document", name)
		}
	}
	return nil
}
