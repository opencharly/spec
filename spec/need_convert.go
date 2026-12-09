package spec

// need_convert.go — the hand-written projection of a candy's authored #CandyNeed onto the
// resolved #Need every node's envelope carries (D-CAP-6, D-HW-1).
//
// Both shapes are GENERATED (cue_types_gen.go), and their capability fields are the same
// anonymous structs, so the projection is a field assignment. The one exception is
// `parameter`: a candy's entry additionally requires `one_of` (the bounded-choice rule) and
// spells the set as `[]Text` rather than `TextSet`, so its entries are narrowed one by one. It
// is hand-written, never generated, because it projects BETWEEN two contracts; neither shape
// owns the other, and no generated type is aliased to do it.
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
		Gpu:        c.Gpu,
		Device:     c.Device,
		Cpu:        c.Cpu,
		Memory:     c.Memory,
		Storage:    c.Storage,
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
	if len(c.Parameter) > 0 {
		// The map value type is Need.Parameter's own generated entry, spelled here so no Go
		// alias is introduced (D-MOD-2, D-LAW-1). `entry` is read from the map to take that
		// type, so the shape appears once.
		n.Parameter = make(map[string]struct {
			Description Text    `yaml:"description,omitempty" json:"description,omitempty"`
			One_of      TextSet `yaml:"one_of,omitempty" json:"one_of,omitempty"`
		}, len(c.Parameter))
		for name, p := range c.Parameter {
			entry := n.Parameter[name]
			entry.Description = p.Description
			entry.One_of = TextSet(p.One_of)
			n.Parameter[name] = entry
		}
	}
	return n
}
