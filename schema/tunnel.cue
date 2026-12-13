package schema

// CUE schema for the RESOLVED tunnel WIRE type — the host-side carrier
// spec.TunnelConfig / spec.TunnelPort that the pod-lifecycle plugins (candy/plugin-deploy-pod's
// podTunnelOp for start/stop, candy/plugin-pod's podTunnelStop for remove) marshal directly over
// the verb:tunnel {method,config} Invoke envelope to candy/plugin-tunnel via InvokeProvider, and
// that the pod quadlet emitter (sdk/deploykit) consumes to render the tailscale serve/funnel +
// cloudflare companion-unit directives.
//
// SINGLE-SOURCED here per the SDD wire-type mandate: `charly task cue-gen` produces the
// Go structs (spec.TunnelConfig / spec.TunnelPort). A plugin that needs the wire carrier
// IMPORTS these defs from this schema; it does not re-declare them. NOT an authoring kind
// (never in #Node/#Step) — a pure generated wire param type, like #BuildStageContext
// (buildctx.cue). @go names match the Go field names the quadlet emitter + tunnel runtime
// reference; the json keys are the wire contract.

// #TunnelConfig — the resolved, ready-to-execute tunnel configuration.
#TunnelConfig: {
	// provider — "tailscale" or "cloudflare".
	provider?: string @go(Provider)
	// tunnel_name — cloudflare: tunnel name.
	tunnel_name?: string @go(TunnelName)
	// hostname — cloudflare: default hostname (from the image dns field).
	hostname?: string @go(Hostname)
	// box_name — for PID file naming / cloudflare tunnel-name default.
	box_name?: string @go(BoxName)
	// ports — all tunneled ports with their access scope.
	ports?: [...#TunnelPort] @go(Ports)
}

// #TunnelPort — a single port to tunnel with its protocol and access scope.
#TunnelPort: {
	// port — the tailscale HTTPS listen port (must be a valid serve/funnel port).
	port?: int @go(Port,type=int)
	// backend_port — the localhost backend port (0 means same as port).
	backend_port?: int @go(BackendPort,type=int)
	// protocol — backend scheme: http | https | https+insecure | tcp |
	// tls-terminated-tcp | ssh | rdp | smb (udp is skipped, never tunneled).
	protocol?: string @go(Protocol)
	// public — true = internet-accessible (funnel), false = private (serve).
	public?: bool @go(Public)
	// hostname — cloudflare: per-port hostname (from the map form).
	hostname?: string @go(Hostname)
}
