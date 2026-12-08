package spec

import (
	"fmt"
)

// deploy_config.go — the methods and defaults over the generated DeployConfig. The shape is
// #DeployConfig in schema/deploy_config.cue and its fields are generated into cue_types_gen.go;
// every field resolves to a spec.* type, so the type carries zero deploykit-only content and
// deploykit.DeployConfig is a type alias onto it. Only the PURE methods live here (Lookup/LookupKey,
// plain map access); the three that reach sdk/kit (DeployedContainerNames/OccupiedHostPorts/
// GlobalEnvForImage) stay in deploykit as free functions taking *spec.DeployConfig — spec never
// imports sdk/kit (the method-set cycle).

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
