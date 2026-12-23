package schema_test

import "testing"

// A duration is one whole number and one unit (DESIGN.cue #Duration), so a length of time has one
// spelling per unit and none that rounds.
func TestDurationForm(t *testing.T) {
	for value, want := range map[string]bool{
		"500ms": true, "90s": true, "30m": true, "2h": true,
		"1h30m": false, "2m0s": false, // more than one unit
		"1.5h": false,                               // a fraction
		"10us": false, "10µs": false, "10ns": false, // finer than a millisecond
		"90": false, "s": false, "-5s": false, "5 s": false, "1d": false, "": false,
	} {
		if err := unify(t, "#Duration", `"`+value+`"`); (err == nil) != want {
			t.Errorf("#Duration accepts %q: %v, want %v", value, err == nil, want)
		}
		// Through a definition that uses it.
		if err := unify(t, "#Readiness", `{per_attempt: "`+value+`"}`); (err == nil) != want {
			t.Errorf("#Readiness accepts per_attempt %q: %v, want %v", value, err == nil, want)
		}
	}
}
