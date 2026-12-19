package spec

import (
	"reflect"
	"testing"
)

var _ func(ProjectLoader) (map[string]PluginRef, error) = ProjectLoader.SystemPlugins

func TestProjectLoader_SystemPluginsSeam(t *testing.T) {
	method, ok := reflect.TypeOf((*ProjectLoader)(nil)).Elem().MethodByName("SystemPlugins")
	if !ok {
		t.Fatal("ProjectLoader is missing the system configuration root")
	}
	want := reflect.TypeOf(func() (map[string]PluginRef, error) { return nil, nil })
	if method.Type != want {
		t.Fatalf("SystemPlugins signature = %s, want %s", method.Type, want)
	}
}
