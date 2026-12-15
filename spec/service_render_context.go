package spec

import (
	"maps"
	"sort"
)

// service_render_context.go — BuildServiceRenderContext and its env helper: the projection of one
// candy service (#Service) onto the render context an init's service template reads. It knows no
// init system and no host state, so charly's deploy-time render and candy/plugin-build's
// build-time render share it.

// SortedEnvList returns env as a deterministically-ordered []KeyValue (template
// iteration order — a Go map has none of its own).
func SortedEnvList(env map[string]string) []KeyValue {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]KeyValue, 0, len(keys))
	for _, k := range keys {
		out = append(out, KeyValue{Key: k, Value: env[k]})
	}
	return out
}

// BuildServiceRenderContext fills the render context of the service `name` from its entry,
// resolving home-relative paths (`~`, `${HOME}`, `$HOME`) against ctx.Home. The init's plugin
// renders its templates against the result alone.
func BuildServiceRenderContext(name string, entry *Service, ctx ServiceRenderContext) ServiceRenderContext {
	ctx.Name = name
	ctx.Scope = entry.EffectiveScope()
	ctx.Restart = entry.EffectiveRestart()
	ctx.Env = make(map[string]string, len(entry.Env))
	maps.Copy(ctx.Env, entry.Env)
	ctx.Exec = string(entry.Exec)
	ctx.WorkingDir = string(entry.WorkingDir)
	ctx.SkillDir = string(entry.SkillDir)
	if ctx.Home != "" {
		ctx.Exec = ExpandPath(ctx.Exec, ctx.Home)
		ctx.WorkingDir = ExpandPath(ctx.WorkingDir, ctx.Home)
		for k, v := range ctx.Env {
			ctx.Env[k] = ExpandPath(v, ctx.Home)
		}
	}
	ctx.EnvList = SortedEnvList(ctx.Env)
	ctx.User = string(entry.User)
	for _, a := range entry.After {
		ctx.After = append(ctx.After, string(a))
	}
	ctx.StopTimeout = entry.StopTimeout
	return ctx
}
