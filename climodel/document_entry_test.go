package climodel_test

import (
	"strings"
	"testing"

	"github.com/opencharly/spec/climodel"
)

func TestDocumentEntryClassifier(t *testing.T) {
	tests := []struct {
		name string
		want climodel.DocumentEntryKind
	}{
		{"default", climodel.DocumentDirectiveEntry},
		{"repo", climodel.DocumentDirectiveEntry},
		{"plugin", climodel.DocumentDirectiveEntry},
		{"import", climodel.DocumentDirectiveEntry},
		{"discover", climodel.DocumentDirectiveEntry},
		{"driver", climodel.DocumentKeeperEntry},
		{"resource", climodel.DocumentKeeperEntry},
		{"local_install", climodel.DocumentKeeperEntry},
		{"section", climodel.DocumentKeeperEntry},
		{"port_range", climodel.DocumentKeeperEntry},
		{"demo-room", climodel.DocumentNodeEntry},
		{"driver-demo", climodel.DocumentNodeEntry},
		{"pod", 0},
		{"check-temporary", 0},
		{"invalid.key", 0},
		{"", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := climodel.ClassifyDocumentEntry(tt.name)
			if tt.want == 0 {
				if got != 0 || err == nil || !strings.Contains(err.Error(), "document key") {
					t.Fatalf("got %d %v; want a key error", got, err)
				}
				return
			}
			if got != tt.want || err != nil {
				t.Fatalf("got %d %v; want %d", got, err, tt.want)
			}
		})
	}
}
