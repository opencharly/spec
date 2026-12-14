package refs

import "testing"

// mustFresh is repoCacheFreshMode where the cache store is expected to open.
func mustFresh(t *testing.T, cachePath, commit string, mode fetchMode) bool {
	t.Helper()
	fresh, err := repoCacheFreshMode(cachePath, commit, mode)
	if err != nil {
		t.Fatal(err)
	}
	return fresh
}
