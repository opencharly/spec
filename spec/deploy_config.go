package spec

import (
	"encoding/json"
	"fmt"
)

// deploy_config.go — SPIKE: DeployConfig relocated from sdk/deploykit/deploy_state.go
// (#55 value-type relocation spike, cluster 2). Every field already resolved to a
// spec.* type (Provides=*spec.ProvidesConfig, Deploy=map[string]spec.DeployNode(=Deploy),
// Sidecar=map[string]json.RawMessage) so the type carries zero deploykit-only content.
// deploykit.DeployConfig becomes a type alias onto this type. Only the two PURE
// methods (Lookup/LookupKey, plain map access) moved with the type — the three
// methods that reach sdk/kit (DeployedContainerNames/OccupiedHostPorts/
// GlobalEnvForImage) stay in deploykit as free functions taking *spec.DeployConfig
// (spec can never import sdk/kit — the method-set cycle the spike flagged).

// DeployConfig represents per-machine deployment overrides ($XDG_CONFIG_HOME/charly/charly.yml).
// Only runtime/deployment fields are supported — build-time fields are structurally excluded.
//
// Schema v4: the top-level map key is `deployment:` (singular, flat). The
// legacy `images:` / `deployments.images.*` nesting is gone — all target
// kinds (host / vm / pod / kubernetes) live under the single `deployment:` map.
type DeployConfig struct {
	Provides *ProvidesConfig       `yaml:"provides,omitempty" json:"provides,omitempty"`
	Deploy   map[string]DeployNode `yaml:"deploy" json:"deploy"`
	// Sidecar carries the project's sidecar-template library as OPAQUE bodies
	// (the raw PluginKinds["sidecar"] map). candy/plugin-sidecar's OpResolve merges
	// these UNDER each deploy node's own overrides; the kernel reads no fields
	// (the sidecar de-type, Cutover D).
	Sidecar map[string]json.RawMessage `yaml:"sidecar,omitempty" json:"sidecar,omitempty"`
	// Cache is the per-host LOCAL cache status (git metadata cache). The unified
	// home for local system state — see spec/loadmodel.go UnifiedFile.Cache.
	Cache *CacheConfig `yaml:"cache,omitempty" json:"cache,omitempty"`
	// Ledger is the per-host INSTALL LEDGER (deploy/candy/step records).
	Ledger *LedgerConfig `yaml:"ledger,omitempty" json:"ledger,omitempty"`
	// System is the per-host LOCAL SYSTEM INFO.
	System *SystemInfo `yaml:"system,omitempty" json:"system,omitempty"`
	// Clean is the per-host RETENTION knobs (schema/clean.cue #CleanSection): the
	// machine-scoped store ceiling D-STORE-7's sweep honours. nil means "unset", and
	// the plugin's own fallback applies — this type carries no default.
	Clean *CleanSection `yaml:"clean,omitempty" json:"clean,omitempty"`
	// PortRange is the local document's `port_range` (DESIGN D-PUB-3): where derived and `auto`
	// publications are leased from. nil means unset.
	PortRange *PortRange `yaml:"port_range,omitempty" json:"port_range,omitempty"`
}

// DefaultPortRange is DESIGN.cue's `_defaultPortRange` (D-PUB-3): the `port_range` derived and
// `auto` publications are leased from where the local document sets none — the schema default, the
// last step of D-DEF-3.
var DefaultPortRange = PortRange{From: 40000, To: 49999}

// EffectivePortRange is the local document's `port_range`, or DefaultPortRange where it sets none.
// Safe on a nil receiver.
func (dc *DeployConfig) EffectivePortRange() PortRange {
	if dc != nil && dc.PortRange != nil {
		return *dc.PortRange
	}
	return DefaultPortRange
}

// Validate reports a port range whose bounds are out of order or out of the port space; the
// CUE def (#PortRange) refuses the same at load.
func (r PortRange) Validate() error {
	if r.From <= 0 || r.To > 65535 || r.To < r.From {
		return fmt.Errorf("port_range %d-%d: want 1 <= from <= to <= 65535", r.From, r.To)
	}
	return nil
}

// Lookup returns the DeployNode for (deployName, instance), or
// (zero, false) when the entry is absent. Safe to call on a nil
// *DeployConfig — lets callers chain
// `loadDeployConfigForRead(...).Lookup(deployName, instance)` without a
// separate nil check. deployName is the charly.yml key base the caller is
// operating on (typically c.Image), NOT the baked image short-name — for a
// kind:check bed or Pattern-B deploy the two differ. Pass the deploy key, never
// a value derived from an image label (see MergeDeployOntoMetadata).
func (dc *DeployConfig) Lookup(deployName, instance string) (DeployNode, bool) {
	if dc == nil {
		return DeployNode{}, false
	}
	entry, ok := dc.Deploy[DeployKey(deployName, instance)]
	return entry, ok
}

// LookupKey looks up a deploy entry by its full charly.yml key (e.g.
// "foo", "foo/instance", "vm:name"). Safe on nil receiver.
func (dc *DeployConfig) LookupKey(key string) (DeployNode, bool) {
	if dc == nil {
		return DeployNode{}, false
	}
	entry, ok := dc.Deploy[key]
	return entry, ok
}
