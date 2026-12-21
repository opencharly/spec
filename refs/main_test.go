package refs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestMain gives the whole package a cache and a per-host document of its own, so no test can
// read or write the developer's.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "refs-test-")
	if err != nil {
		panic(err)
	}
	for k, v := range map[string]string{
		"CHARLY_CACHE_DIR":   filepath.Join(dir, "cache"),
		spec.DeployConfigEnv: filepath.Join(dir, "charly.yml"),
	} {
		if err := os.Setenv(k, v); err != nil {
			panic(err)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
