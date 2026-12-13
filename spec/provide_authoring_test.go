package spec_test

// provide_authoring_test.go — the authored `provide:` key (DESIGN.md:572) and the ONE rule that keeps
// its decomposition from becoming two-surface drift.
//
// The legacy maps (env_provide / mcp_provide / agent_provide) stay accepted only until the authored
// sites counted on spec#368 have migrated. What makes that a WINDOW rather than a permanent second
// surface is the schema's own refusal, PER CAPABILITY ROW: a manifest that provides one capability
// through both `provide:` and its legacy map is a schema error. A legacy map beside a `provide:` row
// that carries a DIFFERENT capability (a `port:` list's `provide.endpoint` beside `env_provide`) is
// not a duplicate and loads.
//
// The arms below are that contract, in the order a reviewer would check it.

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

func validateCandy(t *testing.T, doc string) error {
	t.Helper()
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	v := cuecontext.New().CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	def := v.LookupPath(cue.ParsePath("#Candy"))
	if !def.Exists() {
		t.Fatal("#Candy does not resolve in the shipped schema")
	}
	probe := cuecontext.New().CompileString(doc)
	if probe.Err() != nil {
		return probe.Err()
	}
	return def.Unify(probe).Validate(cue.Concrete(true))
}

// TestProvideIsTheAuthoredSurface: `provide:` authored the way DESIGN.md:572 spells it validates.
func TestProvideIsTheAuthoredSurface(t *testing.T) {
	if err := validateCandy(t, `{description: "d", provide: {env: {FOO: {value: "1"}}}}`); err != nil {
		t.Fatalf("an authored `provide:` must validate: %v", err)
	}
}

// TestLegacyProvideMapIsStillAcceptedForTheWindow: the unmigrated manifests keep loading.
func TestLegacyProvideMapIsStillAcceptedForTheWindow(t *testing.T) {
	if err := validateCandy(t, `{description: "d", env_provide: {FOO: "1"}}`); err != nil {
		t.Fatalf("a legacy provide map must still validate until spec#368 reaches zero: %v", err)
	}
}

// TestAuthoringOneCapabilityThroughBothSurfacesIsRefused is the guard, one arm per duplicate pair the
// capability table defines: `provide.env` with `env_provide`, and an `mcp` `provide.endpoint` with
// `mcp_provide`.
func TestAuthoringOneCapabilityThroughBothSurfacesIsRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"env":      `{description: "d", provide: {env: {FOO: {value: "1"}}}, env_provide: {FOO: "1"}}`,
		"mcp":      `{description: "d", provide: {endpoint: {tools: {port: 8190, protocol: "mcp", path: "/mcp"}}}, mcp_provide: [{name: "tools", url: "http://x:8190/mcp"}]}`,
		"mcp+http": `{description: "d", provide: {endpoint: {ui: {port: 8188, protocol: "http"}, tools: {port: 8190, protocol: "mcp"}}}, mcp_provide: [{name: "tools", url: "http://x:8190/mcp"}]}`,
	} {
		err := validateCandy(t, doc)
		if err == nil {
			t.Errorf("%s: a candy providing one capability through BOTH `provide:` and its legacy map must be a schema error — the duplication must not be able to grow", name)
			continue
		}
		if !strings.Contains(err.Error(), "never both") {
			t.Errorf("%s: the refusal must name the rule so the author knows what to delete: %v", name, err)
		}
	}
}

// TestADifferentCapabilityCoexistsWithTheLegacyMaps: a `provide:` row that carries a capability no
// legacy map carries is not a duplicate. This is the shape `charly migrate` writes for a `port:` list
// (D-PUB: `provide.endpoint`, no `mcp` protocol) on a candy that still has every legacy map, and the
// shape that must keep loading until spec#368 reaches zero.
func TestADifferentCapabilityCoexistsWithTheLegacyMaps(t *testing.T) {
	for name, doc := range map[string]string{
		"endpoint beside env_provide":      `{description: "d", provide: {endpoint: {"port-9000": {port: 9000}}}, env_provide: {FOO: "1"}}`,
		"http endpoint beside mcp_provide": `{description: "d", provide: {endpoint: {ui: {port: 8188, protocol: "http"}}}, mcp_provide: [{name: "tools", url: "http://x:8190/mcp"}]}`,
		"endpoint beside agent_provide":    `{description: "d", provide: {endpoint: {"port-9000": {port: 9000}}}, agent_provide: [{provider: "p", protocol_version: 1}]}`,
		"env beside mcp_provide":           `{description: "d", provide: {env: {FOO: {value: "1"}}}, mcp_provide: [{name: "tools", url: "http://x:8190/mcp"}]}`,
		"all three legacy maps":            `{description: "d", provide: {endpoint: {"port-9000": {port: 9000}}}, env_provide: {FOO: "1"}, mcp_provide: [{name: "tools", url: "http://x:8190/mcp"}], agent_provide: [{provider: "p", protocol_version: 1}]}`,
	} {
		if err := validateCandy(t, doc); err != nil {
			t.Errorf("%s: providing a capability no legacy map carries must validate: %v", name, err)
		}
	}
}

// TestProvideRefusesATypeWithNoProvideRow: the §8 table still decides WHICH types may be provided.
// `secret` declares no provide row (spec#368), so authoring one is a schema error — the same
// refusal A-0's gatherer raises at runtime, here at the earliest possible moment.
func TestProvideRefusesATypeWithNoProvideRow(t *testing.T) {
	if err := validateCandy(t, `{description: "d", provide: {secret: {k: {}}}}`); err == nil {
		t.Fatal("`secret` has no provide row in the capability table, so authoring one must be refused")
	}
}
