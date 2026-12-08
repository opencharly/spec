package spec

// field_cover.go — the SHAPE of the schema's cover table (DESIGN §14.5, D-DEF-6; S9).
// The table itself is generated: schema/vocab_gen.go's FieldCovers, from the
// @covers(<kind>=<name>) markings on the schema's named-entry maps. This file holds
// only the type and the two kind constants, so a resolver can switch on a kind
// without naming a capability word of its own (D-CORE-2).

// FieldCover is one named-entry map's cover marking (S9, D-DEF-6): the declaration
// kind and the declaration name the map's entry default expands over.
//
// The two kinds are the attribute's own vocabulary, not a capability type:
//   - CoverProvide covers the effective provides of the capability type named by
//     Name — the named entries under a composed node's `provide` map, entry Name.
//   - CoverDeclare covers the entries the composed candies declare under the map
//     named by Name.
//
// Which map carries which marking is schema data (FieldCovers); a map the schema
// does not mark covers nothing and keeps its own entries alone.
type FieldCover struct {
	Kind string
	Name string
}

const (
	// CoverProvide is the @covers kind whose declarations are the effective provides
	// of the capability type FieldCover.Name.
	CoverProvide = "provide"
	// CoverDeclare is the @covers kind whose declarations are the entries the composed
	// candies declare under the map FieldCover.Name.
	CoverDeclare = "declare"
)
