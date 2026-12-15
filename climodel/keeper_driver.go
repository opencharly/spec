package climodel

import (
	"fmt"

	"cuelang.org/go/cue"

	"github.com/opencharly/spec/spec"
)

// ResolveKeeperDriver validates an already decoded keeper-local document and
// projects its driver override using the canonical #Document and #Driver
// definitions. The caller must establish keeper origin; never pass a merged
// repository or imported document. An absent override uses #Driver defaults.
func ResolveKeeperDriver(local map[string]any) (spec.Driver, error) {
	var out spec.Driver
	if local == nil {
		return out, fmt.Errorf("a keeper document must be a mapping")
	}
	if err := loadGeneratedSchema(); err != nil {
		return out, err
	}
	input := generatedSchema.ctx.Encode(local)
	if err := ValidateCUEInput(generatedSchema.value, "#Document", input); err != nil {
		return out, err
	}
	driver := generatedSchema.value.LookupPath(cue.MakePath(cue.Def("Driver")))
	if value := input.LookupPath(cue.MakePath(cue.Str("driver"))); value.Exists() {
		driver = driver.Unify(value)
	}
	if err := driver.Decode(&out); err != nil {
		return spec.Driver{}, fmt.Errorf("resolve keeper driver: %w", err)
	}
	return out, nil
}
