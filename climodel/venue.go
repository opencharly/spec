package climodel

import (
	"fmt"

	cuejson "cuelang.org/go/encoding/json"

	"github.com/opencharly/spec/spec"
)

// DecodeVenueOutputJSON validates one resolved venue before converting it to
// its generated Go carrier. CUE retains integer literals inside the recursive
// venue union. Validation establishes shape only, not a grant of access.
func DecodeVenueOutputJSON(payload []byte) (spec.VenueOutput, error) {
	var out spec.VenueOutput
	if err := decodeVenueBearingJSON(payload, "#VenueOutput", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// DecodeCheckInputJSON validates one check-row input before converting it to its
// generated Go carrier: the verb's own config, the resolved venue and the optional
// run_as. The venue is part of the envelope, so the CUE-first venue path validates
// the whole value and retains integer literals in the recursive venue union.
func DecodeCheckInputJSON(payload []byte) (spec.CheckInput, error) {
	var out spec.CheckInput
	if err := decodeVenueBearingJSON(payload, "#CheckInput", &out); err != nil {
		return spec.CheckInput{}, err
	}
	return out, nil
}

// The venue-bearing shapes (the venue union and the check row's input that embeds
// it) take this path; the usual typed JSON decoder handles other shapes, including
// those with base64-encoded bytes.
func decodeVenueBearingJSON(payload []byte, definition string, dst any) error {
	if err := loadGeneratedSchema(); err != nil {
		return err
	}
	expr, err := cuejson.Extract("venue.json", payload)
	if err != nil {
		return fmt.Errorf("decode JSON for %s: %w", definition, err)
	}
	obj := generatedSchema.ctx.BuildExpr(expr)
	if err := ValidateCUEInput(generatedSchema.value, definition, obj); err != nil {
		return err
	}
	if err := obj.Decode(dst); err != nil {
		return fmt.Errorf("decode validated %s: %w", definition, err)
	}
	return nil
}
