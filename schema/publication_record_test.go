package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
)

// TestAPortIsRecordedWithItsPlace (D-PUB-2, D-NEST-5): what has a port says of which transport it is, and whose address
// it has where that is none of this host.
func TestAPortIsRecordedWithItsPlace(t *testing.T) {
	record := compileShipped(t).LookupPath(cue.ParsePath("#PublicationRecord"))
	for text, good := range map[string]bool{
		`{address: "127.0.0.1", port: 41000, mode: "pinned", transport: "tcp"}`:                       true,
		`{address: "127.0.0.1", port: 41000, mode: "auto", transport: "udp", around: "shop.db"}`:      true,
		`{address: "127.0.0.1", port: 41000, mode: "pinned"}`:                                         false,
		`{address: "127.0.0.1", port: 41000, mode: "pinned", transport: "sctp"}`:                      false,
		`{address: "127.0.0.1", port: 41000, mode: "pinned", transport: "tcp", around: "the shop"}`:   false,
		`{address: "127.0.0.1", port: 41000, mode: "pinned", transport: "tcp", around: "shop", a: 1}`: false,
	} {
		if err := unifiesWith(record, text); (err == nil) != good {
			t.Errorf("%s: %v, want it accepted: %v", text, err, good)
		}
	}
}
