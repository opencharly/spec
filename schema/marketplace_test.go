package schema_test

// marketplace_test.go — the #Marketplace value contract (schema/marketplace.cue): the DESIGN §15
// marketplace: kind's typed shape — description, the corpus's authored metadata (D-KIND-6), the
// family map and settings — and the family's bundle and MCP servers. The closed
// definition refuses every field outside that shape.

import (
	"testing"

	"cuelang.org/go/cue"
	"github.com/opencharly/spec/spec"
)

// TestMarketplace_ValidatesDesignShape — the marketplace node of DESIGN.md's typed-kinds example.
func TestMarketplace_ValidatesDesignShape(t *testing.T) {
	const example = `{
	description: "The skill corpus published to the agent harnesses."
	caption: "OpenCharly"
	imprint: "opencharly-marketplace"
	keeper: "aitrawog"
	codebase: "opencharly/marketplace"
	homepage: "https://github.com/opencharly/charly"
	license: "MIT"
	settings: {enabled_family: ["core", "build"]}
	family: {
		core: {
			bundle: "charly-core"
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

// TestMarketplaceFamily_ValidatesEveryField — a family fills its bundle, caption, category (defaulting
// to development), keyword, profile and both forms of an mcp_server; the minimal family is its bundle.
func TestMarketplaceFamily_ValidatesEveryField(t *testing.T) {
	for name, body := range map[string]string{
		"minimal family": `{bundle: "charly-core"}`,
		"full family": `{
	bundle: "charly-core"
	caption: "Charly core"
	category: "commands"
	description: "Bring boxes to life."
	keyword: ["deploy", "build"]
	profile: ["developer", "container"]
	mcp_server: {
		charly: {command: "charly", arg: ["mcp", "serve"], env: {CHARLY_HOME: "/tmp"}}
		docs: {url: "https://example.com/mcp"}
		twice: {command: "serve", arg: ["-v", "-v"]}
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

// TestMarketplace_RefusesFieldsOutsideTheShape — the closed definition refuses every field outside
// DESIGN's shape: a name or version on the marketplace, `families`, `settings.enabled_plugins` or
// `settings.enabled_plugin`, and a family's `mcp_servers`, `profiles` or `version`.
func TestMarketplace_RefusesFieldsOutsideTheShape(t *testing.T) {
	for name, body := range map[string]string{
		"a name, a version and families": `{name: "charly-plugins", version: "2026.272.0616", families: {core: {category: "commands"}}}`,
		"a name field":                   `{description: "d", family: {}, name: "charly-plugins"}`,
		"a version field":                `{description: "d", family: {}, version: "2026.272.0616"}`,
		"a families field":               `{description: "d", families: {core: {category: "commands"}}}`,
		"settings.enabled_plugins":       `{description: "d", family: {}, settings: {enabled_plugins: ["core"]}}`,
		"settings.enabled_plugin":        `{description: "d", family: {}, settings: {enabled_plugin: ["core"]}}`,
		"a family's mcp_servers":         `{description: "d", family: {core: {mcp_servers: [{name: "x"}]}}}`,
		"a family's profiles":            `{description: "d", family: {core: {profiles: ["developer"]}}}`,
		"a family's server":              `{description: "d", family: {core: {server: {s: {url: "https://example.com/mcp"}}}}}`,
		"a family's version":             `{description: "d", family: {core: {version: "2026.272.0616"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := unifyDef(t, "#Marketplace", body); err == nil {
				t.Error("#Marketplace accepted a field outside DESIGN's shape — the closed definition constrains nothing")
			}
		})
	}
}

// marketplaceBase — the required fields of a valid #Marketplace, so each case below varies one
// field and fails for that field alone, never for a field it left out.
const marketplaceBase = `description: "d", caption: "C", imprint: "c-marketplace", keeper: "k", codebase: "o/m", license: "MIT"`

// TestMarketplace_ValidatesTheBase — the base the invalid-value cases vary is itself valid.
func TestMarketplace_ValidatesTheBase(t *testing.T) {
	body := `{` + marketplaceBase + `, family: {core: {bundle: "c-core"}}}`
	if err := unifyDefMode(t, "#Marketplace", body, cue.Concrete(true)); err != nil {
		t.Fatalf("#Marketplace rejects the base of the invalid-value cases:\n%v", err)
	}
}

// TestMarketplace_RequiresAndRefusesValues — description, the corpus's metadata (D-KIND-6) and family
// are required, each family's bundle is required, and each field's own vocabulary or type holds.
func TestMarketplace_RequiresAndRefusesValues(t *testing.T) {
	const fam = `family: {core: {bundle: "c-core"}}`
	for name, body := range map[string]string{
		"missing description":        `{caption: "C", imprint: "c-marketplace", keeper: "k", codebase: "o/m", license: "MIT", ` + fam + `}`,
		"missing caption":            `{description: "d", imprint: "c-marketplace", keeper: "k", codebase: "o/m", license: "MIT", ` + fam + `}`,
		"missing imprint":            `{description: "d", caption: "C", keeper: "k", codebase: "o/m", license: "MIT", ` + fam + `}`,
		"missing keeper":             `{description: "d", caption: "C", imprint: "c-marketplace", codebase: "o/m", license: "MIT", ` + fam + `}`,
		"missing codebase":           `{description: "d", caption: "C", imprint: "c-marketplace", keeper: "k", license: "MIT", ` + fam + `}`,
		"missing license":            `{description: "d", caption: "C", imprint: "c-marketplace", keeper: "k", codebase: "o/m", ` + fam + `}`,
		"missing family":             `{` + marketplaceBase + `}`,
		"imprint not a name":         `{description: "d", caption: "C", imprint: "C Marketplace", keeper: "k", codebase: "o/m", license: "MIT", ` + fam + `}`,
		"codebase as a url":          `{description: "d", caption: "C", imprint: "c-marketplace", keeper: "k", codebase: "https://github.com/o/m", license: "MIT", ` + fam + `}`,
		"homepage not a url":         `{` + marketplaceBase + `, homepage: "github.com/o/m", ` + fam + `}`,
		"family without bundle":      `{` + marketplaceBase + `, family: {core: {}}}`,
		"bundle not a name":          `{` + marketplaceBase + `, family: {core: {bundle: "Charly Core"}}}`,
		"family as a list":           `{` + marketplaceBase + `, family: [{name: "core"}]}`,
		"unknown profile":            `{` + marketplaceBase + `, family: {core: {bundle: "c-core", profile: ["admin"]}}}`,
		"duplicate profile":          `{` + marketplaceBase + `, family: {core: {bundle: "c-core", profile: ["user", "user"]}}}`,
		"category outside the table": `{` + marketplaceBase + `, family: {core: {bundle: "c-core", category: "providers"}}}`,
		"mcp server of no form":      `{` + marketplaceBase + `, family: {core: {bundle: "c-core", mcp_server: {s: {}}}}}`,
		"mcp server of both forms":   `{` + marketplaceBase + `, family: {core: {bundle: "c-core", mcp_server: {s: {command: "x", url: "https://example.com/mcp"}}}}}`,
		"env beside an mcp url":      `{` + marketplaceBase + `, family: {core: {bundle: "c-core", mcp_server: {s: {url: "https://example.com/mcp", env: {A: "b"}}}}}}`,
		"mcp server arg not a list":  `{` + marketplaceBase + `, family: {core: {bundle: "c-core", mcp_server: {s: {command: "x", arg: "y"}}}}}`,
		"bad mcp server url":         `{` + marketplaceBase + `, family: {core: {bundle: "c-core", mcp_server: {s: {url: "not-a-url"}}}}}`,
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
	m.Caption = "OpenCharly"
	m.Imprint = "opencharly-marketplace"
	m.Keeper = "aitrawog"
	m.Codebase = "opencharly/marketplace"
	m.License = "MIT"
	m.Family = map[string]spec.MarketplaceFamily{
		"core": {
			Bundle:      "charly-core",
			Description: "Bring boxes to life.",
			Keyword:     spec.TextSet{"deploy"},
			Profile:     []string{"developer"},
			Mcp_server: map[string]spec.McpServer{
				"charly": {"command": "charly", "arg": []string{"mcp", "serve"}},
			},
		},
	}
	m.Settings = spec.MarketplaceSettings{Enabled_family: spec.NameSet{"core", "build"}}
	if m.Description == "" || m.Imprint == "" || m.Family["core"].Bundle == "" ||
		m.Family["core"].Mcp_server["charly"]["command"] == nil || len(m.Settings.Enabled_family) != 2 {
		t.Fatal("spec.Marketplace is not fillable — the generated types are missing")
	}
	var h spec.Hook
	h.Description = "Refuses a force-push before it reaches the remote."
	h.Location = ".agents/hooks/guard-push.sh"
	h.Event = "pre_tool_use"
	h.Wire = true
	if h.Description == "" || h.Location == "" || h.Event == "" || !h.Wire {
		t.Fatal("spec.Hook is not fillable — the generated type is missing")
	}
}
