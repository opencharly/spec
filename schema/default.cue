package schema

// default.cue — the node form of the one `default` primitive (DESIGN §14.5, D-DEF-1, D-DEF-2), copied
// from DESIGN.cue. A default is written `default` and only so; the value form is a `use:` entry's
// `default` (#ParameterUse, #EnvUse), the selection form is a subsystem's `default` (#SubsystemRow,
// capability.cue), and the node form is the #NodeDefault below.
//
// Inside any map of named entries — `publish:`, `mount:` — the key `default` is the entry default
// (D-DEF-4): its fields apply to every entry that does not name them. In a map marked with
// @covers(<kind>=<name>) it applies to every DECLARED entry as well (D-DEF-6): a declared name the
// map does not itself name becomes an entry carrying the default's fields alone, and the declaration
// supplies the rest at realization. The marking is schema data — the generated cover table the one
// resolver reads (D-DEF-3) — so core names no capability word (D-CORE-2). Because `default` is a
// #Name, the entry default has the entry's own type with no shape of its own; that the key is
// reserved is a rule the schema cannot express (DESIGN §12.4), so it is the loader's.

// A literal host path, or one relative to `~/` or to a root token (D-STORE-13).
#HostPath: =~"^(/|~/|\\$(CHARLY_(CONFIG|DATA|STATE|CACHE)_HOME|CHARLY_RUNTIME_DIR|XDG_(CONFIG|DATA|STATE|CACHE)_HOME|XDG_RUNTIME_DIR)(/|$))[^$]*$"

// A path below a root names no variable and never leaves the root (D-SCH-7). The type says which root, so core
// finds the files a node names by their type alone.
#RelPath:     =~"^[^/$~][^$]*$" & !~"(^|/)\\.\\.(/|$)" // below the root of a repository; in a node, a file of it
#VolumePath:  =~"^[^/$~][^$]*$" & !~"(^|/)\\.\\.(/|$)" // below the root of the volume a pull fills

// A mount (D-VOL-2): how a pod or vm mounts one volume. Its key is a declared mount point, or any name
// with its own `path`. `name` mounts a top-level volume node; without it the mount realizes an implicit
// inner node, which `type` and `host` configure.
#Mount: {
	path?:     #GuestPath
	name?:     #Name | null // null clears an inherited name (§14.5, D-DEF-5)
	writable?: bool @go(,type=*bool) // tri-state: an unnamed value is absent, so a less specific step can supply it
	type?:     or(_volumeBackingWord)
	host?:     #HostPath
}

// A volume node: the volume itself, with its own lifecycle (§17.8, D-VOL-5). `from` fills it
// once, `pull` fills what is missing; an `external` volume is mounted, never created, filled or
// removed. Its realized name is its node's D-NEST-4 foreign name (D-VOL-3), so no name or path
// says how the volume is used.
#VolumeFields: { // D-VOL-5
	from?:    #Ref @ref(source, box, volume) // optional — without it the volume starts empty (D-VOL-7)
	type:     *"bind" | or(_volumeBackingWord) // D-VOL-3: a directory under the data root unless placed otherwise
	host?:    #HostPath
	config?:  #Opaque // S10: the backing's own options
	lease?:   or(_leaseModeWord) // D-VOL-6: only `exclusive` takes effect; `shared` against an exclusive mount point is refused (D-VAL-18)
	external: *false | bool
	pull?:    [...#Pull]
}

// D-PULL-1: one pull is a download, a tool's command, or a pinned source placed under a sub-path.
// Each arm requires its one key; the shared fields DESIGN.cue spreads are spelled in each arm here,
// because this module does not use definition-spread (it needs @experiment(explicitopen)).
#PullAlt: {
	url: {
		url!:     #Url
		to?:      #VolumePath
		sha256?:  #Sha256
		secret?:  #Name
		extract: *false | bool
	}
	command: {
		command!:   #Text
		guard!:     #Guard
		after?:     #NameSet
		background: *false | bool
		timeout:    *"60s" | #Duration
		run_as?:    #Account
	}
	source: {
		source!: #Ref @ref(source)
		to?:     #VolumePath
	}
}
#Pull: or([for _, a in #PullAlt {a}])

// Where a cluster places a workload (D-DEP-1): every field is the workload's own, so a cluster's
// `default:` can supply it where the workload names none (§14.5).
#Placement: {
	namespace?:     #Name
	node_selector?: {[#Name]: #Text} @go(NodeSelector,type=map[string]Text)
	priority?:      #Name
	toleration?:    [...#Opaque] // S10: a toleration is a foreign Kubernetes payload, so its shape stays the owning system's
	pull_policy?:   or(_pullPolicyWord) @go(PullPolicy)
	pull_secret?:   [...#Name] @go(PullSecret)
	storage?:       #Name // the storage provisioner the workload's claims use
	instancetype?:  #Name // a KubeVirt guest's instancetype
	preference?:    #Name // a KubeVirt guest's preference
}

// D-DEF-2: the node form of a default — a partial of the fields a pod or vm writes. A box's, a candy's, a
// cluster's and a document's `default:` all have this one shape. It never defaults identity or
// authorization (`from`, `connect`, `disposable`, `preemptible`, `ephemeral`): those are not fields of it.
#NodeDefault: {
	publish?:     {[#Name]: #Publication} @go(Publish,type=map[string]Publication) @covers(provide=endpoint) // D-DEF-6: its entry default covers the provided endpoints
	mount?:       *{default: {}} | {[#Name]: #Mount} @go(Mount,type=map[string]Mount) @covers(declare=mount) // D-DEF-6: covers the mount points the composed candies declare; D-VOL-2: the schema's own step mounts every one
	placement?:   #Placement
	need?:        #Need
	use?:         #Use
	update_gate?: or(_updateGateWord) @go(UpdateGate)
	concurrency?: #Count
}

// D-CANDY-10: where a box is published — a registry host, its port, and an optional namespace path
// (`ghcr.io/opencharly`). The host grammar is #Hostname's, written once.
_hostPattern:   "[a-z0-9]([a-z0-9.-]*[a-z0-9])?"
#ImageRegistry: =~"^\(_hostPattern)(:[0-9]+)?(/[a-z0-9._-]+)*$"

// D-DEF-2: a document's `default:` — the node form plus the one document-level host-bound value, the
// registry its boxes are published to (D-CANDY-10). The local document's overrides the project's along
// the one chain core's linker resolves (D-DEF-3). A box's own fields are never defaulted: a repository
// shares them through a base box or candy its boxes compose (`from:`, `require:`).
#DocumentDefault: {
	#NodeDefault...
	image_registry?: #ImageRegistry @go(ImageRegistry)
}

// --- vocabulary tables (S3) --------------------------------------------------
// #Placement.pull_policy: when a cluster pulls a workload's image. Each word's `native` is the
// cluster's own policy name, which its generator writes (D-NAME-3).
_pullPolicy: {
	[#Word]: #NativeRow
	always:     {native: "Always"}
	if_missing: {native: "IfNotPresent"}
	never:      {native: "Never"}
} @vocab(spec)
_pullPolicyWord: [for w, _ in _pullPolicy {w}]
