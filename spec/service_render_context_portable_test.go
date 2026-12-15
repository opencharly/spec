package spec

import (
	"reflect"
	"testing"
)

// BuildServiceRenderContext is the projection every init template renders against. A field the
// schema allows on a service but this projection drops is unreachable from any template, so each
// #Service field is asserted here.
func TestBuildServiceRenderContextCarriesEveryServiceField(t *testing.T) {
	entry := &Service{
		Exec:        "~/bin/svc --dir $HOME/data",
		User:        "app",
		Restart:     "on_failure",
		After:       NameSet{"db", "cache"},
		Env:         map[string]string{"DATA": "${HOME}/data"},
		WorkingDir:  "/srv/svc",
		SkillDir:    "/srv/skills",
		Scope:       "user",
		StopTimeout: "20s",
	}
	ctx := BuildServiceRenderContext("svc", entry, ServiceRenderContext{Home: "/home/app"})

	want := ServiceRenderContext{
		Name:        "svc",
		Exec:        "/home/app/bin/svc --dir /home/app/data",
		User:        "app",
		Restart:     "on_failure",
		After:       []string{"db", "cache"},
		Env:         map[string]string{"DATA": "/home/app/data"},
		EnvList:     []KeyValue{{Key: "DATA", Value: "/home/app/data"}},
		WorkingDir:  "/srv/svc",
		SkillDir:    "/srv/skills",
		Scope:       "user",
		StopTimeout: "20s",
		Home:        "/home/app",
	}
	if !reflect.DeepEqual(ctx, want) {
		t.Errorf("BuildServiceRenderContext =\n%+v\nwant\n%+v", ctx, want)
	}
}

// A service that sets only its command takes the schema's defaults.
func TestBuildServiceRenderContextDefaults(t *testing.T) {
	ctx := BuildServiceRenderContext("svc", &Service{Exec: "/usr/bin/svc"}, ServiceRenderContext{})
	if ctx.Scope != "system" || ctx.Restart != "always" {
		t.Errorf("scope/restart = %q/%q, want system/always", ctx.Scope, ctx.Restart)
	}
}
