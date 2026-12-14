package spec

import (
	"fmt"
	"reflect"
)

// need_convert.go — the hand-written projection of a candy's authored #CandyNeed onto the
// resolved #Need every node's envelope carries (D-CAP-6, D-HW-1).
//
// DESIGN.cue writes #CandyNeed as `{#Need..., parameter?: …}`: the same capability entries,
// plus a candy parameter that additionally requires `one_of` (D-SCH-7). Both Go shapes are
// GENERATED (cue_types_gen.go). An entry that both sides type identically is assigned; an
// entry the generator emits as an anonymous struct whose fields come out in another order
// (the leasable entries, whose `exclusive` the #LeaseFields spread adds), and the parameter
// entry, are projected field by field by name. It is hand-written, never generated, because
// it projects BETWEEN two contracts; neither shape owns the other.
func (c *CandyNeed) AsNeed() Need {
	if c == nil {
		return Need{}
	}
	n := Need{
		Env:        c.Env,
		Secret:     c.Secret,
		Endpoint:   c.Endpoint,
		Network:    c.Network,
		Harness:    c.Harness,
		Device:     c.Device,
		Cpu:        c.Cpu,
		Mount:      c.Mount,
		Nesting:    c.Nesting,
		Isolation:  c.Isolation,
		Privilege:  c.Privilege,
		Driver_api: c.Driver_api,
		Kind:       c.Kind,
		Verb:       c.Verb,
		Subcommand: c.Subcommand,
		Type:       c.Type,
		Api:        c.Api,
	}
	projectEntries(c.Gpu, &n.Gpu)
	projectEntries(c.Memory, &n.Memory)
	projectEntries(c.Storage, &n.Storage)
	projectEntries(c.Parameter, &n.Parameter)
	return n
}

// projectEntries copies every entry of src into *dst, field by field by name; an authored
// empty map stays a non-nil empty map, so a need written `gpu: {}` stays distinguishable from none. Both entry
// types are generated from one CUE shape, so every destination field has a source field of
// the same name and type; a missing one is a generator change this projection must follow,
// and it panics naming the field rather than dropping it.
func projectEntries[S, D any](src map[string]S, dst *map[string]D) {
	if src == nil {
		return
	}
	out := make(map[string]D, len(src))
	for name, s := range src {
		var d D
		sv := reflect.ValueOf(s)
		dv := reflect.ValueOf(&d).Elem()
		for i := range dv.NumField() {
			field := dv.Type().Field(i).Name
			v := sv.FieldByName(field)
			if !v.IsValid() {
				panic(fmt.Sprintf("spec: projecting %T onto %T: the source has no field %s", s, d, field))
			}
			dv.Field(i).Set(v)
		}
		out[name] = d
	}
	*dst = out
}
