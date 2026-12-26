package climodel

import "github.com/opencharly/spec/spec"

// DecodeVenueOutputJSON validates one resolved venue before converting it to
// its generated Go carrier. CUE retains integer literals inside the recursive
// venue union. Validation establishes shape only, not a grant of access.
func DecodeVenueOutputJSON(payload []byte) (spec.VenueOutput, error) {
	var out spec.VenueOutput
	if err := decodeSent("#VenueOutput", payload, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// DecodeCheckInputJSON validates one check-row input before converting it to its
// generated Go carrier: the verb's own config, the resolved venue and the optional
// run_as.
func DecodeCheckInputJSON(payload []byte) (spec.CheckInput, error) {
	var out spec.CheckInput
	if err := decodeSent("#CheckInput", payload, &out); err != nil {
		return spec.CheckInput{}, err
	}
	return out, nil
}

// decodeSent is DecodeReceivedJSON without the defaults: a venue is handed on as core sent it.
func decodeSent(definition string, payload []byte, dst any) error {
	if err := loadGeneratedSchema(); err != nil {
		return err
	}
	sent, _, err := receive(generatedSchema.ctx, generatedSchema.value, definition, payload)
	if err != nil {
		return err
	}
	return sent.Decode(dst)
}
