package schemacompose

import (
	"testing"
	"testing/fstest"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// TestAPluginStatesTheSkillKindWithSpecsFields — a plugin's own module defines the body of `skill`
// with #SkillFields, and the category of a marketplace's family with #SkillCategoryWord (D-SCH-11).
func TestAPluginStatesTheSkillKindWithSpecsFields(t *testing.T) {
	ctx := cuecontext.New()
	plugin, err := ServedSchema(ctx, fstest.MapFS{"schema/kinds.cue": {Data: []byte(`package schema

import "github.com/opencharly/spec/schema"

#Skill: {schema.#SkillFields...}
#MarketplaceFamily: {category: *"development" | schema.#SkillCategoryWord}
`)}}, "schema")
	if err != nil {
		t.Fatal(err)
	}
	const required = `description: "How to deploy.", location: ".agents/skills/deploy/SKILL.md", family: "core"`
	for _, c := range []struct {
		name, definition, body string
		valid                  bool
	}{
		{"the required fields", "#Skill", `{` + required + `}`, true},
		{"every field", "#Skill", `{` + required + `, category: "commands", trigger: ["deploy"], agent: {tool: ["Read"]}, owner: "charly"}`, true},
		{"no location", "#Skill", `{description: "How to deploy.", family: "core"}`, false},
		{"a category that is no word of the table", "#Skill", `{` + required + `, category: "other"}`, false},
		{"a field that spec does not have", "#Skill", `{` + required + `, content: "text"}`, false},
		{"the default category", "#MarketplaceFamily", `{}`, true},
		{"a category of the table", "#MarketplaceFamily", `{category: "images"}`, true},
		{"a family's category that is no word of the table", "#MarketplaceFamily", `{category: "other"}`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := plugin.LookupPath(cue.ParsePath(c.definition)).Unify(ctx.CompileString(c.body)).Validate(cue.Concrete(true))
			if (err == nil) != c.valid {
				t.Errorf("%s: %v, want valid=%v", c.body, err, c.valid)
			}
		})
	}
}
