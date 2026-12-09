package spec

// need_convert.go — the hand-written projection of a candy's authored #CandyNeed onto the
// resolved #Need every node's envelope carries (D-CAP-6, D-HW-1).
//
// Both shapes are GENERATED (cue_types_gen.go), and their capability fields are the same
// anonymous structs, so the projection is a field assignment. The one exception is
// `parameter`: a candy's entry additionally requires `one_of` (D-SCH-7) and spells the set as
// `[]Text` rather than `TextSet`, so its entries are narrowed one by one. It is hand-written,
// never generated, because it projects BETWEEN two contracts; neither shape owns the other.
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
		n.Parameter = make(map[string]needParameter, len(c.Parameter))
		for name, p := range c.Parameter {
			n.Parameter[name] = needParameter{Description: p.Description, One_of: TextSet(p.One_of)}
		}
	}
	return n
}

// needParameter is an ALIAS of Need.Parameter's entry type (identical fields and tags), so a
// `map[string]needParameter` is the map type Need declares and the candy's entries can be
// narrowed into it without a second shape.
type needParameter = struct {
	Description Text    `yaml:"description,omitempty" json:"description,omitempty"`
	One_of      TextSet `yaml:"one_of,omitempty" json:"one_of,omitempty"`
}
