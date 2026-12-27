package schema

import "list"

// capability.cue — the authored capability-ask surface (mechanisms M3 and M4), ported from
// DESIGN.cue, not re-designed.
//
// DESIGN.cue is the single schema copy, and it declares this contract in full: the M4 host words
// (`_gpu`, `_device`, `_isolation`, …), the capability table (`#CapabilityRow`, `_capability`), the
// M3 driver table its `driver_api` row draws its words from (`#DriverRow`, `_driver`), and the role
// vocabulary its last row loops over (`_role`). This file is that declaration moved into the
// contract module so Go can be generated from it — the NAMES, the WORD TABLES and the FIELD SETS
// are DESIGN.cue's.
//
// The primitives it names are DESIGN.cue's too, byte for byte, because a port that re-spells a
// primitive is not a port; the ones the module already declares are REUSED, never re-declared:
// #Word and #Ref (audit.cue), #Text (stage.cue), #Count (stage.cue), #Size (00_common.cue),
// #AbsPath and #SecretUse (secret.cue).
//
// Every mechanism word here has one meaning in this module. CUE unifies two definitions of one
// name silently — two unrelated `_device` tables would merge with exit 0, and neither `cue-gen`
// nor `go build` refuses it — so the libvirt vocabularies carry their own names
// (`_libvirtVideoDevice`, `_libvirtFilesystemDriver` in vm.cue, `_volumeAccessMode` in
// deploy.cue), and schema/capability_port_test.go pins each word set exactly.
// ── the primitives this contract names, ported from DESIGN.cue ──
#Name:        =~"^[a-z][a-z0-9]*(-[a-z0-9]+)*$" // D-NEST-4: a user name, never `--`
#EnvName:     =~"^[A-Za-z_][A-Za-z0-9_]*$"
#Port:        int & >0 & <65536
#Hostname:    =~"^\(_hostPattern)$" // the one host grammar, shared with #ImageRegistry (default.cue)
#InitNeutral: string & !~"%[a-zA-Z(]" // D-CANDY-3
#TextSet:     [...#Text] & list.UniqueItems()
#Repo:        =~"^([a-z0-9-]+\\.[a-z0-9.-]+/)?[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$" & !~"^github\\.com/" // D-REF-3: owner/name on GitHub, host/owner/name elsewhere

// #Account is an account a system already has (D-NAME-2). It is never an option of a command and never a `${NAME}`.
#Account: =~"^[^-$:\\s][^:\\s]*$"

// #AccountNumber is the number of a user or a group in a check (D-VERB-11). `root` has 0.
#AccountNumber: int & >=0

// #Release — the CalVer form of a tag (D-REF-11).
#Release: =~"^v[0-9]{4}\\.[0-9]{3}\\.[0-9]{4}$"
// D-REF-11: a commit of a repository, and a tag that is not one.
#Rev:           =~"^[0-9a-f]{40}$"
#RepositoryTag: =~"^[A-Za-z0-9_][A-Za-z0-9._/+-]*$" & !~"^[0-9a-f]{40}$" & !~"\\.\\.|//|[/.]$"
// D-REF-3: the one written form of a repository reference, for every host and every document.
#RepositoryRef: =~"^@[a-z0-9-]+\\.[a-z0-9.-]+/[A-Za-z0-9-]+/[A-Za-z0-9_.-]+:[A-Za-z0-9_][A-Za-z0-9._/+-]*$" & !~"\\.\\.|//|[/.]$"
// #PluginSet — a document's `plugin:` (D-PLUG-4): each entry keyed by the plugin's word, the
// repository's name after `plugin-` (D-PLUG-1), so one plugin has one key in every document.
// @go(-): Go holds a document's `plugin:` as map[string]RepositoryRef (spec/config.go), so the set
// is schema-only.
#PluginSet: {[#Name]~(K, _): #RepositoryRef & =~"/plugin-\(K):"} @go(-)
#NativeRow:   {native?: #Text}

// ── M4: the host words a need may name ──
//
// DESIGN.cue marks its own tables @vocab(core)/@vocab(registry); the shipped contract marks every
// word table @vocab(spec), which is what schemagen reads, so the value is `spec` here for all of them.
_gpu: {nvidia: {}, amd: {}, intel: {}} @vocab(spec) // `gpu: {}` names no vendor: any GPU (D-HW-9)
_gpuWord: [for w, _ in _gpu {w}]
// ONE declaration, carrying both the row pattern and the rows: the S3 gate reads a table as one
// struct literal ("a table is one home", D-PAT-2), and a pattern inside a struct literal is not a
// second home — it is what makes every row a `#NativeRow`. `cue` does not iterate the pattern when
// it derives `_deviceWord`, so the list is DESIGN's eight words.
_device: {
	[#Word]: #NativeRow
	kvm:       {native: "/dev/kvm"}
	render:    {native: "/dev/dri"}
	fuse:      {native: "/dev/fuse"}
	tun:       {native: "/dev/net/tun"}
	vhost_net: {native: "/dev/vhost-net"}
	vsock:     {native: "/dev/vsock"}
	hwrng:     {native: "/dev/hwrng"}
	kfd:       {native: "/dev/kfd"}
} @vocab(spec)
_deviceWord: [for w, _ in _device {w}]
_isolation: {microvm: {}, userns: {}} @vocab(spec)
_isolationWord: [for w, _ in _isolation {w}]
#IsolationWord: or(_isolationWord) @owner(core)
_privilege: {rootful: {}} @vocab(spec)
_privilegeWord: [for w, _ in _privilege {w}]
// D-HW-15: what a deployment reaches beyond loopback and the networks bound to it.
_outbound: {internet: {}} @vocab(spec)
_outboundWord: [for w, _ in _outbound {w}]
#OutboundWord: or(_outboundWord) @owner(core)
_memory: {ram: {}, shm: {}} @vocab(spec)
_memoryWord: [for w, _ in _memory {w}]
_cpu: {core: {}} @vocab(spec)
_cpuWord: [for w, _ in _cpu {w}]
_storage: {root: {}} @vocab(spec)
_storageWord: [for w, _ in _storage {w}]

// ── M3: the driver table (D-DRV-1, D-DRV-3) ──
//
// `_capability.driver_api` keys off `_driverWord`, so the table it derives from is part of this
// port even though the brief names only the word list: a word list is DESIGN's to derive, and a
// literal copy of it would be exactly the re-spelling this file exists to avoid.
_form: {image: {}, disk: {}, volume: {}} @vocab(spec)
_formWord: [for w, _ in _form {w}]
_capture: {filesystem: {}, process: {}} @vocab(spec)
_captureWord: [for w, _ in _capture {w}]
#CaptureWord: or(_captureWord)
_leaseMode: {shared: {}, exclusive: {}} @vocab(spec)
_leaseModeWord: [for w, _ in _leaseMode {w}]
#LeaseModeWord: or(_leaseModeWord)
_transport: {tcp: {}, udp: {}} @vocab(spec)
_transportWord: [for w, _ in _transport {w}]
_protocol: {http: {}, mcp: {}, grpc: {}} @vocab(spec)
_protocolWord: [for w, _ in _protocol {w}]
#ProtocolWord: or(_protocolWord)
_access: {exec: {}, copy: {}, log: {}, console: {}, display: {}, forward: {}} @vocab(spec)
_accessWord: [for w, _ in _access {w}]
// D-VENUE-5: a plugin reaches each access through a method of its name; `display` through the
// endpoint the venue output carries.
_methodAccessWord: [for w, _ in _access if w != "display" {w}]
_accessWay: {for w in _methodAccessWord {(w): w & or(_methodWord)}} @owner(core)
// Every pluggable subsystem whose driver the local document chooses (D-DRV-1), and the `driver`
// methods its drivers serve.
// D-DRV-1: a subsystem's `default` selects one of its own drivers (the selection form of D-DEF-1).
#SubsystemRow: {default!: or(_driverWord), method!: [...or(_roleMethod.driver)] & list.UniqueItems()}
_lifecycleMethod: ["realize", "transition", "status", "admit", "activate", "log", "copy", "console", "venue", "capture", "restore", "grant"]
_subsystem: [#Word]: #SubsystemRow
_subsystem: {
	pod:        {default: "podman", method: _lifecycleMethod}
	vm:         {default: "libvirt", method: _lifecycleMethod}
	kubernetes: {default: "kind", method: _lifecycleMethod}
	local:      {default: "local", method: _lifecycleMethod}
	agent:      {default: "pi", method: _lifecycleMethod}
	volume:     {default: "volume", method: ["realize", "transition", "status"]}
	secret:     {default: "secret_service", method: ["read", "write", "enumerate", "erase"]}
} @vocab(spec)
_subsystemWord: [for w, _ in _subsystem {w}]

#DriverRow: {
	subsystem!: or(_subsystemWord)
	form?:      [...or(_formWord)] & list.UniqueItems()
	access?:    [...or(_accessWord)] & list.UniqueItems()
	capture?:   [...or(_captureWord)] & list.UniqueItems()
	grant?:     {[or(_leasableWord)]: or(_leaseModeWord)}
	outbound?:  [...#OutboundWord] & list.UniqueItems() // D-HW-15: the reach it can grant
	bind?:      [...or(_appliedWord)] & list.UniqueItems()  // D-CAP-9: the bound types it applies
	network_share?: [...or(_subsystemWord)] & list.UniqueItems() // D-CAP-9: the subsystems whose networks it shares
	tool?:      #Text
}
// ONE declaration, carrying the row pattern and the rows (see `_device` above): `_driverWord`
// derives DESIGN's driver words, and every row is a `#DriverRow`.
_driver: {
	[#Word]: #DriverRow
	podman:         {subsystem: "pod", bind: ["env", "secret", "network"], network_share: ["pod"], tool: "podman", form: ["image"], access: ["exec", "copy", "log", "console", "forward"], capture: ["filesystem", "process"], grant: {gpu: "shared", device: "shared"}, outbound: ["internet"]}
	docker:         {subsystem: "pod", bind: ["env", "secret", "network"], network_share: ["pod"], tool: "docker", form: ["image"], access: ["exec", "copy", "log", "console", "forward"], capture: ["filesystem"], grant: {gpu: "shared", device: "shared"}, outbound: ["internet"]}
	containerd:     {subsystem: "pod", bind: ["env", "secret", "network"], network_share: ["pod"], form: ["image"], access: ["exec", "copy", "log", "console", "forward"], capture: ["filesystem"], grant: {gpu: "shared", device: "shared"}, outbound: ["internet"]}
	bubblewrap:     {subsystem: "pod", bind: ["env", "secret"], tool: "bwrap", form: ["image"], access: ["exec", "log", "console"]}
	libvirt:        {subsystem: "vm", bind: ["env", "secret", "network"], network_share: ["vm"], tool: "virsh", form: ["disk"], access: ["exec", "copy", "log", "console", "display", "forward"], capture: ["filesystem", "process"], grant: {gpu: "exclusive", device: "exclusive"}, outbound: ["internet"]}
	qemu:           {subsystem: "vm", bind: ["env", "secret", "network"], network_share: ["vm"], form: ["disk"], access: ["exec", "copy", "log", "console", "display", "forward"], capture: ["filesystem"], grant: {gpu: "exclusive", device: "exclusive"}, outbound: ["internet"]}
	krun:           {subsystem: "vm", bind: ["env", "secret"], form: ["image"], access: ["copy", "log", "console", "forward"], capture: ["filesystem"], grant: {gpu: "shared"}, outbound: ["internet"]}
	kind:           {subsystem: "kubernetes", bind: ["env", "secret", "network"], network_share: ["kubernetes"], tool: "kind", access: ["exec", "copy", "log", "forward"], capture: ["filesystem"], outbound: ["internet"]}
	k3s:            {subsystem: "kubernetes", bind: ["env", "secret", "network"], network_share: ["kubernetes"], tool: "k3s", access: ["exec", "copy", "log", "forward"], capture: ["filesystem"], outbound: ["internet"]}
	pi:             {subsystem: "agent", bind: ["env", "secret"], tool: "pi", form: ["image"], access: ["exec", "console"], outbound: ["internet"]}
	tmux:           {subsystem: "agent", bind: ["env", "secret"], tool: "tmux", form: ["image"], access: ["exec", "console"], outbound: ["internet"]}
	secret_service: {subsystem: "secret"}
	gpg:            {subsystem: "secret", tool: "gpg"}
	file:           {subsystem: "secret"}
	local:          {subsystem: "local", bind: ["env", "secret"], outbound: ["internet"]}
	volume:         {subsystem: "volume"}
} @vocab(spec)
_driverWord: [for w, _ in _driver {w}]
_subsystemDriver: {for k, _ in _subsystem {(k): [for w, r in _driver if r.subsystem == k {w}]}}
// D-DRV-1: a subsystem's default is one of its own drivers; `cue vet` of the package checks it.
_subsystemDefault: {for k, r in _subsystem {(k): r.default & or(_subsystemDriver[k])}}

// D-DRV-1: one driver per subsystem, a word of that subsystem's rows of the driver table.
#Driver: {for s, d in _subsystemDefault {(s): *d | or(_subsystemDriver[s])}}

// D-DRV-1: the one driver row selected by the realizing keeper; not authored.
#SelectedDriverAlt: {
	for s, words in _subsystemDriver {(s): {(s)!: or(words)}}
} @owner(core) @go(-)
#SelectedDriver: or([for _, a in #SelectedDriverAlt {a}])

// ── the roles a registry key names (D-ROLE-6), the capability table's last row ──
_role: [#Word]: {core: *false | bool}
_role: {kind: {}, driver: {}, verb: {}, subcommand: {}, type: {}, api: {}, host: {core: true}} @vocab(spec)
_roleWord: [for w, _ in _role {w}]

// ── one table of capability types; a need and a provide are rows of it (M4) ──
//
// A capability type: what its entries are keyed by, what a need entry and a provide entry add,
// whether it is a leasable host resource, and — for a type whose keys name nodes — the kinds they
// may name (`ref`, S9). Only a leasable type's entry is `exclusive` or not (D-HW-8), so `exclusive`
// on any other type is not a field.
#CapabilityRow: {
	key!:     _
	need?:    _
	provide?: _
	use?:     _ // what a `use:` entry carries: its need entry's fields, and a `default` where the type has a value
	lease:    *false | bool
	ref?:     [...string]
}
// ONE declaration: the pattern and the rows live in one literal (see `_device`). The plugin
// role rows derive from the same table as the registry, excluding the core-only host role.
_capability: {
	[#Word]: #CapabilityRow
	env:        {key: #EnvName, need: {}, use: #EnvUse, provide: #EnvProvide}
	parameter:  {key: #Name, need: #ParameterNeed, use: #ParameterUse, provide: #ParameterProvide} // D-SCH-9
	secret:     {key: #Name, need: {}, use: #SecretUse}
	endpoint:   {key: #Name, need: #EndpointNeed, use: #EndpointNeed, provide: #Endpoint}
	network:    {key: #Name, need: {}, use: {}, provide: {}}
	harness:    {key: #Ref, need: {}, use: {}, ref: ["harness"]}
	gpu:        {key: or(_gpuWord), need: #GpuNeed, use: #GpuNeed, lease: true}
	device:     {key: or(_deviceWord), need: {}, use: {}, lease: true}
	cpu:        {key: or(_cpuWord), need: #CountNeed, use: #CountNeed, lease: true}
	memory:     {key: or(_memoryWord), need: #SizeNeed, use: #SizeNeed, lease: true}
	storage:    {key: or(_storageWord), need: #SizeNeed, use: #SizeNeed, lease: true}
	isolation:  {key: #IsolationWord, need: {}, use: {}} // D-HW-7: a boundary is a need, never a runtime setting
	privilege:  {key: or(_privilegeWord), need: {}, use: {}}
	outbound:   {key: #OutboundWord, need: {}, use: {}} // D-HW-15: reach beyond the bound networks is a need or a use
	driver_api: {key: #DriverWord, need: {}, use: {}}
	for r, role in _role if !role.core {(r): {key: #Word, need: {}, use: {}, provide: {}}}
	host: {key: #ServedRow, need: {}, use: {}} // D-ROLE-7: what a command asks core for
} @vocab(spec)
_capabilityWord: [for w, _ in _capability {w}]
_leasableWord: [for w, r in _capability if r.lease {w}]

// D-CAP-1: a capability's strength is the key it is written under — `need:` MUST be set, `use:` CAN
// be set — never a field of the entry. Only a `use:` entry carries a `default`.
#LeaseFields: {exclusive: *false | bool} // D-HW-8
#EnvProvide: {value!: #InitNeutral} // D-CANDY-3
#EnvUse:     {default?: #InitNeutral}

// A parameter: a value a node takes from whoever references it. A candy's is a bounded choice,
// never a substitution (D-SCH-9); a pipeline's is any text.
#ParameterNeed:    {description?: #Text, one_of?: #TextSet}
#ParameterUse:     {#ParameterNeed..., default?: #Text}
#ParameterProvide: {value!: #Text}
// D-SCH-9: a candy's parameter is a bounded choice, so its entry carries `one_of`.
#CandyParameterNeed: {#ParameterNeed..., one_of!: #TextSet}
#CandyParameterUse:  {#ParameterUse..., one_of!: #TextSet}
#CandyNeed: {#Need..., parameter?: {[#Name]: #CandyParameterNeed}} // D-SCH-9
#CandyUse:  {#Use..., parameter?: {[#Name]: #CandyParameterUse}}   // D-SCH-9

#EndpointNeed: {protocol!: or(_protocolWord)}
#CountNeed: {count!: #Count}
#SizeNeed: {size!: #Size}
#GpuNeed: {memory?: #Size} // D-HW-11: the device memory a deployment needs on the card

// An endpoint the content serves: its port and transport, and the protocol, path and host name it
// is reached by. A deployment publishes endpoints by name (D-VAL-13). `listen: "loopback"` says the
// server listens on its guest loopback only, and the realized deployment relays it (D-CAP-9).
#Endpoint: {
	port!:     #Port
	transport: *"tcp" | or(_transportWord)
	protocol?: or(_protocolWord)
	path?:     #AbsPath
	host?:     #Hostname
}
// An endpoint resolved where a check runs (D-VERB-8): its address with the `host` and `port`
// that reach it there.
#ResolvedEndpoint: {#Endpoint..., host!: #Hostname}
