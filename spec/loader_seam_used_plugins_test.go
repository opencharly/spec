package spec

import (
	"reflect"
	"testing"
)

// Compile-time pin of the word-walk seam: this method expression type-checks only if
// ProjectLoader declares UsedPlugins with exactly this signature. charly core answers the host
// `closure` row's `used` column through it (D-PLUG-6) and may not import sdk/loaderkit, where the
// walk lives (charly/import_purity_test.go).
var _ func(ProjectLoader, map[string][]WordUse, []ClosurePlugin) ([]ClosurePlugin, error) = ProjectLoader.UsedPlugins

// TestProjectLoader_UsedPluginsSeam states the contract: the closure goes in as the host row's own
// entries (#ClosurePlugin) and comes back with Used set, so core builds no second closure type.
func TestProjectLoader_UsedPluginsSeam(t *testing.T) {
	m, ok := reflect.TypeOf((*ProjectLoader)(nil)).Elem().MethodByName("UsedPlugins")
	if !ok {
		t.Fatal("ProjectLoader must declare UsedPlugins(docs map[string][]WordUse, closure []ClosurePlugin) ([]ClosurePlugin, error)")
	}
	want := reflect.TypeOf(func(map[string][]WordUse, []ClosurePlugin) ([]ClosurePlugin, error) { return nil, nil })
	if m.Type != want {
		t.Fatalf("UsedPlugins signature = %s, want %s", m.Type, want)
	}
}
