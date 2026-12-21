package spec

import (
	"reflect"
	"testing"
)

// TestProjectLoaderHasNoClosureMethods: the plugin closure, its `used` column and the system
// configuration's plugin roots are core's own (DESIGN §3.1, D-PLUG-5, D-PLUG-6), so the loader seam
// declares no method that computes them.
func TestProjectLoaderHasNoClosureMethods(t *testing.T) {
	typ := reflect.TypeOf((*ProjectLoader)(nil)).Elem()
	for _, name := range []string{"UsedPlugins", "SystemPlugins"} {
		if _, ok := typ.MethodByName(name); ok {
			t.Errorf("ProjectLoader declares %s: the closure is core's, not a seam of the loader", name)
		}
	}
}
