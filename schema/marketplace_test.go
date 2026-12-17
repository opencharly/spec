package schema_test

// marketplace_test.go — the #Marketplace value contract (schema/marketplace.cue): the DESIGN §15
// marketplace: kind's typed shape — description, the family map and settings — and the family's
// MCP server rows and servers. The legacy name/version/families shape is refused by the closed
// definition.

import (
	"testing"

	"cuelang.org/go/cue"
	"github.com/opencharly/spec/spec"
)

// TestMarketplace_ValidatesDesignShape — the marketplace node of DESIGN.md's typed-kinds example.
func TestMarketplace_ValidatesDesignShape(t *testing.T) {
	const example = `{
	description: "The skill corpus published to the agent harnesses."
	settings: {enabled_plugin: ["core", "build"]}
	family: {
		core: {
			description: "Bring boxes to life."
			keyword: ["deploy"]
			mcp_server: {
				charly: {command: "charly", arg: ["mcp", "serve"]}
			}
		}
	}
}`
	if err := unifyDefMode(t, "#Marketplace", example, cue.Concrete(true)); err != nil {
		t.Errorf("#Marketplace rejects DESIGN's example:\n%v", err)
	}
}

// TestMarketplaceFamily_ValidatesEveryField — a family fills category (defaulting to development),
// keyword, profile, mcp_server and the two server arms; the minimal family is just its category.
func TestMarketplaceFamily_ValidatesEveryField(t *testing.T) {
	for name, body := range map[string]string{
		"minimal family": `{}`,
		"full family": `{
	category: "commands"
	description: "Bring boxes to life."
	keyword: ["deploy", "build"]
	profile: ["developer", "container"]
	mcp_server: {
		charly: {command: "charly", arg: ["mcp", "serve"], env: {CHARLY_HOME: "/tmp"}}
		docs: {url: "https://example.com/mcp"}
	}
	server: {
		remote: {url: "https://example.com/mcp"}
		local: {argv: ["charly", "mcp", "serve"]}
	}
}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDefMode(t, "#MarketplaceFamily", body, cue.Concrete(true)); err != nil {
				t.Errorf("#MarketplaceFamily rejects a DESIGN-shaped family:\n%v", err)
			}
		})
	}
}

// TestMarketplace_RejectsLegacyShape — the legacy marketplace fields (name, version, families,
// settings.enabled_plugins, family.mcp_servers, family.profiles, family.version) are closed out.
func TestMarketplace_RejectsLegacyShape(t *testing.T) {
	for name, body := range map[string]string{
		"legacy marketplace":     `{name: "charly-plugins", version: "2026.272.0616", families: {core: {category: "commands"}}}`,
		"legacy name":            `{description: "d", family: {}, name: "charly-plugins"}`,
		"legacy version":         `{description: "d", family: {}, version: "2026.272.0616"}`,
		"legacy families":        `{description: "d", families: {core: {category: "commands"}}}`,
		"legacy enabled_plugins": `{description: "d", family: {}, settings: {enabled_plugins: ["core"]}}`,
		"legacy mcp_servers":     `{description: "d", family: {core: {mcp_servers: [{name: "x"}]}}}`,
		"legacy profiles":        `{description: "d", family: {core: {profiles: ["developer"]}}}`,
		"legacy family version":  `{description: "d", family: {core: {version: "2026.272.0616"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDef(t, "#Marketplace", body); err == nil {
				t.Error("#Marketplace accepted a legacy field — the closed definition constrains nothing")
			}
		})
	}
}

// TestMarketplace_RequiresAndRefusesValues — description and family are required, and each field's
// own vocabulary or type holds.
func TestMarketplace_RequiresAndRefusesValues(t *testing.T) {
	for name, body := range map[string]string{
		"missing description":        `{family: {}}`,
		"missing family":             `{description: "d"}`,
		"family as a list":           `{description: "d", family: [{name: "core"}]}`,
		"unknown profile":            `{description: "d", family: {core: {profile: ["admin"]}}}`,
		"duplicate profile":          `{description: "d", family: {core: {profile: ["user", "user"]}}}`,
		"category outside the table": `{description: "d", family: {core: {category: "providers"}}}`,
		"server with no arm":         `{description: "d", family: {core: {server: {s: {command: "x"}}}}}`,
		"argv server not a list":     `{description: "d", family: {core: {server: {s: {argv: "charly"}}}}}`,
		"bad mcp server url":         `{description: "d", family: {core: {mcp_server: {s: {url: "not-a-url"}}}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDefMode(t, "#Marketplace", body, cue.Concrete(true)); err == nil {
				t.Error("#Marketplace accepted an invalid value — the field constrains nothing")
			}
		})
	}
}

// TestMarketplaceTypesAreGenerated — the generated Go types are values a generator or plugin can fill.
func TestMarketplaceTypesAreGenerated(t *testing.T) {
	var m spec.Marketplace
	m.Description = "The skill corpus published to the agent harnesses."
	m.Family = map[string]spec.MarketplaceFamily{
		"core": {
			Description: "Bring boxes to life.",
			Keyword:     spec.TextSet{"deploy"},
			Profile:     []string{"developer"},
			Mcp_server: map[string]spec.McpServerRow{
				"charly": {Command: "charly", Arg: spec.TextSet{"mcp", "serve"}},
			},
		},
	}
	m.Settings = spec.MarketplaceSettings{Enabled_plugin: spec.NameSet{"core", "build"}}
	if m.Description == "" || m.Family["core"].Mcp_server["charly"].Command == "" || len(m.Settings.Enabled_plugin) != 2 {
		t.Fatal("spec.Marketplace is not fillable — the generated types are missing")
	}
	var h spec.Hook
	h.Description = "Refuses a force-push before it reaches the remote."
	h.Event = "pre_tool_use"
	h.Language = "sh"
	h.Wire = true
	if h.Description == "" || h.Event == "" || h.Language == "" || !h.Wire {
		t.Fatal("spec.Hook is not fillable — the generated type is missing")
	}
}
