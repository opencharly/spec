package spec

import "sort"

// tunnel_resolve.go — the pure tunnel-config RESOLUTION value-transform: a box's endpoints plus
// the publications its deployment realized become a ready-to-execute TunnelConfig. Every input is a
// spec value type, so it is a spec-hosted contract transform any plugin reaches without an sdk import.

// sortedEndpointNames orders a box's endpoints by name, so a tunnel's port list is deterministic.
func sortedEndpointNames(eps map[string]Endpoint) []string {
	names := make([]string, 0, len(eps))
	for n := range eps {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// TunnelConfigFromMetadata creates a TunnelConfig from a box's endpoints and the publications its
// deployment realized. It is the SINGLE tunnel-resolution entry point. A tunnel scope's ports name
// the box's GUEST endpoint ports, which an author knows (D-CAP-8); each tunnelled endpoint's backend
// is the host port its deployment published it on (D-PUB-1, D-PUB-3), and its scheme is the
// endpoint's own protocol, `http` by default. An endpoint that was not published cannot be
// tunnelled, because nothing on the host serves it.
func TunnelConfigFromMetadata(meta *BoxMetadata, published map[string]PublicationRecord) *TunnelConfig {
	if meta == nil || meta.Tunnel == nil {
		return nil
	}

	t := meta.Tunnel
	cfg := &TunnelConfig{
		Provider: t.Provider,
		BoxName:  meta.Box,
	}

	public := make(map[int]bool)
	hostnames := make(map[int]string)
	for _, p := range t.Public.Ports {
		public[p] = true
	}
	for p, h := range t.Public.PortMap {
		public[p] = true
		hostnames[p] = h
	}
	private := make(map[int]bool)
	for _, p := range t.Private.Ports {
		private[p] = true
	}

	for _, name := range sortedEndpointNames(meta.Endpoint) {
		ep := meta.Endpoint[name]
		rec, ok := published[name]
		if !ok {
			continue
		}
		guest := int(ep.Port)
		isPublic := t.Public.All || public[guest]
		isPrivate := !isPublic && (t.Private.All || private[guest])
		if !isPublic && !isPrivate {
			continue
		}
		proto := "http"
		if ep.Protocol != "" {
			proto = ep.Protocol
		}
		cfg.Ports = append(cfg.Ports, TunnelPort{
			Port:        rec.Port,
			BackendPort: rec.Port,
			Protocol:    proto,
			Public:      isPublic,
			Hostname:    hostnames[guest],
		})
	}

	// Cloudflare defaults
	if cfg.Provider == "cloudflare" {
		cfg.TunnelName = t.Tunnel
		if cfg.TunnelName == "" {
			cfg.TunnelName = "charly-" + meta.Box
		}
		cfg.Hostname = meta.DNS
	}

	return cfg
}
