package spec

import (
	"encoding/json"
	"fmt"
	"strings"
)

// loadmodel.go — the loader-RESULT type family (#55 Phase B): the typed, in-memory
// DATA a project's charly.yml loads into, relocated from sdk/loaderkit (UnifiedFile,
// InlineCandy, ValidationError, CandyCandidate, the ProjectTemplates projection) so
// charly core and every loader-consuming plugin share ONE definition through the
// types-only spec module — dropping their sdk/loaderkit import where it was type-only.
//
// These are genuinely wire-shaped DATA carriers (spec.*/map/plain fields), NOT
// mechanism: the kind-blind WALK + registry-coupled MATERIALIZE that PRODUCE a
// UnifiedFile stay in sdk/loaderkit. The projection METHODS below (ProjectConfig,
// ProjectTemplates, the PluginKinds accessors, ResolvePluginKindViaPlugin/
// DecodePluginKindMap) need nothing beyond uf's own fields + other spec types, so
// they travel with the type. The ONE method that could NOT move — ProjectDeployConfig
// (returns *deploykit.DeployConfig, and spec must never import a mechanism kit) — is a
// deploykit FREE FUNCTION now: deploykit.ProjectDeployConfig(uf). loaderkit's
// ResolveOpts stays put too: it embeds *buildkit.{Init,Distro,Builder}Config mechanism
// config, so it is correctly-placed loader mechanism, not a wire type.

// UnifiedFile is the full schema of a single unified-format YAML document. Every field is
// optional — a file with only `distro:` is valid (typical for the embedded build vocabulary); a
// file with only `deploy:` is valid; etc.
type UnifiedFile struct {
	Version string `yaml:"version,omitempty" json:"version,omitempty"`
	// Repo is this project's canonical repo identity (e.g. "github.com/opencharly/charly").
	// Optional; only meaningful on the ROOT file.
	Repo string `yaml:"repo,omitempty" json:"repo,omitempty"`
	// Import is the SINGLE composition statement. A list whose items are either a bare string
	// (flat import into THIS root namespace) or a single-key map `alias: ref` (a namespaced
	// child import). See ImportList (load_directives.go).
	Import   ImportList     `yaml:"import,omitempty" json:"import,omitempty"`
	Discover DiscoverConfig `yaml:"discover,omitempty" json:"discover,omitempty"`
	// Plugin is the document's `plugin:` (D-PLUG-4): the plugins it declares, by name.
	Plugin map[string]PluginRef `yaml:"plugin,omitempty" json:"plugin,omitempty"`
	// Default is the document's `default:` (#DocumentDefault, DESIGN §14.5, D-DEF-2): the node form
	// plus image_registry (D-CANDY-10). A box's own fields are never defaulted.
	Default *DocumentDefault `yaml:"default,omitempty" json:"default,omitempty"`
	// Section is each plugin's own section of the LOCAL document (#DocumentSection, D-STORE-2):
	// the build plugin's (D-STORE-15) and the operations plugin's (D-STORE-16).
	Section *DocumentSection `yaml:"section,omitempty" json:"section,omitempty"`
	// Box is the generic kind-keyed IMAGE map (P6): name → opaque marshaled BoxConfig.
	Box BoxMap `yaml:"box,omitempty" json:"box,omitempty"`
	// Candy is the generic kind-keyed LAYER map: name → opaque marshaled InlineCandy.
	Candy map[string]json.RawMessage `yaml:"candy,omitempty" json:"candy,omitempty"`
	// Deploy is the flat name-keyed deploy map (the canonical `deploy:` surface).
	Deploy   map[string]DeployNode `yaml:"deploy,omitempty" json:"deploy,omitempty"`
	Provides *ProvidesConfig       `yaml:"provides,omitempty" json:"provides,omitempty"`

	// Cache is the per-host LOCAL cache status (git metadata cache). Lives in the
	// per-host charly.yml ($XDG_CONFIG_HOME/charly/charly.yml) — the single home for local
	// system state — NOT in ad-hoc JSON files under $XDG_CACHE_HOME/charly/repos. Shape:
	// schema/cache.cue #CacheConfig.
	Cache *CacheConfig `yaml:"cache,omitempty" json:"cache,omitempty"`
	// Ledger is the per-host INSTALL LEDGER (deploy/candy/step records). The
	// unified home for what is installed on this host, replacing the per-deploy
	// JSON files under ~/.config/charly/installed/. Shape: schema/ledger.cue
	// #LedgerConfig.
	Ledger *LedgerConfig `yaml:"ledger,omitempty" json:"ledger,omitempty"`
	// System is the per-host LOCAL SYSTEM INFO (hostname, distro, kernel, arch,
	// GPU, …). Shape: schema/system.cue #SystemInfo.
	System *SystemInfo `yaml:"system,omitempty" json:"system,omitempty"`
	// Clean is the per-host RETENTION knobs. Shape: schema/clean.cue #CleanSection.
	// nil means "unset" — the fallback lives in the retention plugin, never here.
	Clean *CleanSection `yaml:"clean,omitempty" json:"clean,omitempty"`

	// PluginKinds holds entities of KINDS contributed by plugins (a kind the core has no typed
	// map for). NAME-KEYED: kind word → entity NAME → canonical body (opaque JSON). Built-in
	// kinds decode into their typed maps above. Host-internal — never serialized.
	PluginKinds map[string]map[string]json.RawMessage `yaml:"-" json:"-"`

	// Namespaces holds child namespaces mounted by namespaced `import:` entries (alias →
	// fully-resolved isolated UnifiedFile). NOT authored directly — populated by the
	// materialize pass. Entries are referenced qualified, e.g. `base: cachyos.cachyos`.
	Namespaces map[string]*UnifiedFile `yaml:"-"`

	// RootDir is this UnifiedFile's OWN base directory — the dir its root document's SrcDir
	// names. Set once per materialize, for both the top-level project and each mounted
	// namespace. Empty for a project-less / synthetic UnifiedFile.
	RootDir string `yaml:"-"`
}

// InlineCandy is a candy declared inline in the unified file's `candy:` map. Mutually exclusive
// options: `from:` points at a directory to scan (the loader's CandyScanner seam), OR the inline
// body defines the candy (same fields as the candy manifest, flattened via yaml:",inline").
type InlineCandy struct {
	From      string `yaml:"from,omitempty" json:"from,omitempty"`
	CandyYAML `yaml:",inline"`
	// Manifest carries the discovery manifest filename for a `From:` directory so the candy
	// scan reads the right file. Not YAML-authored; carried through the opaque candy-map fold
	// via JSON, hence exported + json-tagged.
	Manifest string `yaml:"-" json:"__manifest,omitempty"`
}

// DecodeInlineCandy decodes one opaque layer body into the InlineCandy loader shape.
func DecodeInlineCandy(raw json.RawMessage) (*InlineCandy, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var il InlineCandy
	if err := json.Unmarshal(raw, &il); err != nil {
		return nil, false
	}
	return &il, true
}

// EncodeInlineCandy marshals a loader InlineCandy into its opaque body.
func EncodeInlineCandy(il *InlineCandy) json.RawMessage {
	raw, err := json.Marshal(il)
	if err != nil {
		// An InlineCandy always marshals (plain struct + generated spec fields); a failure is a
		// programming error.
		panic("EncodeInlineCandy: " + err.Error())
	}
	return raw
}

// BoxConfig decodes the authored image config for name; ok=false when absent.
func (uf *UnifiedFile) BoxConfig(name string) (BoxConfig, bool) {
	return BoxConfigFrom(uf.Box, name)
}

// HasBox reports whether an image named name is present.
func (uf *UnifiedFile) HasBox(name string) bool { _, ok := uf.Box[name]; return ok }

// BoxNames returns the image names, sorted.
func (uf *UnifiedFile) BoxNames() []string { return BoxNamesOf(uf.Box) }

// SetBox stores an authored image config under name (marshaling it opaque) — the shared
// SetBoxInto fold (R3, parser consolidation F2.4).
func (uf *UnifiedFile) SetBox(name string, b BoxConfig) {
	uf.Box = SetBoxInto(uf.Box, name, b)
}

// SetCandy stores a layer under name (marshaling it opaque) — the shared
// SetCandyInto fold (R3, parser consolidation F2.4).
func (uf *UnifiedFile) SetCandy(name string, il *InlineCandy) {
	uf.Candy = SetCandyInto(uf.Candy, name, il)
}

// VM/Pod/Kubernetes/Local are DERIVED accessors over uf.PluginKinds[disc] — the 4
// standalone-substrate-TEMPLATE kinds fold into PluginKinds generically (no per-kind-word
// switch). Each returns the opaque name→body map for its kind (nil when none configured); the
// kernel never decodes the bodies itself — consuming PLUGINS decode a body into the concrete
// kind they need.
func (uf *UnifiedFile) VM() map[string]json.RawMessage          { return uf.PluginKinds["vm"] }
func (uf *UnifiedFile) Pod() map[string]json.RawMessage         { return uf.PluginKinds["pod"] }
func (uf *UnifiedFile) Kubernetes() map[string]json.RawMessage  { return uf.PluginKinds["kubernetes"] }
func (uf *UnifiedFile) Kindcluster() map[string]json.RawMessage { return uf.PluginKinds["kindcluster"] }
func (uf *UnifiedFile) Local() map[string]json.RawMessage       { return uf.PluginKinds["local"] }

// Beds returns every disposable R10 bed in the fold, keyed by QUALIFIED name. In
// the unified node-form model a bed IS a `disposable: true` deploy, so the bed set
// is derived directly from the disposable deploys in the Deploy map. Members are
// instruments (brought up alongside a driver), never standalone beds.
//
// This is the ONE bed-enumeration source: it folds LOCAL beds (bare name) and
// every imported NAMESPACE's beds (`ns.name`), recursively for nested namespaces —
// the SAME qualified-key convention FillBoxPlans uses. It replaces the former
// local-only CheckBeds() plus the bool-only loaderkit.bedRef(), which disagreed
// on namespace scope and made a namespaced bed validate-but-not-run.
func (uf *UnifiedFile) Beds() map[string]DeployNode {
	if uf == nil {
		return nil
	}
	beds := map[string]DeployNode{}
	uf.collectBeds("", beds, map[*UnifiedFile]bool{})
	return beds
}

// collectBeds folds this file's local beds under prefix, then recurses into every
// namespace with the namespace segment prepended (`ns.name`, nested `nsA.nsB.name`).
//
// The guard is an ANCESTOR stack (path-scoped): a mutual import (`main` imports
// `sub`, `sub` imports `main`) makes the Namespaces graph cyclic, so an unguarded
// recursion loops forever. A global visited set would drop a shared namespace
// legitimately mounted at multiple alias paths, so the stack clears on the way out
// and only a genuine back-edge (a namespace already on the current path) is skipped.
func (uf *UnifiedFile) collectBeds(prefix string, out map[string]DeployNode, ancestors map[*UnifiedFile]bool) {
	if uf == nil || ancestors[uf] {
		return
	}
	ancestors[uf] = true
	defer delete(ancestors, uf)
	for name, node := range uf.Deploy {
		if node.IsDisposable() && node.MemberOf == "" {
			key := name
			if prefix != "" {
				key = prefix + "." + name
			}
			out[key] = node
		}
	}
	for ns, sub := range uf.Namespaces {
		if sub == nil {
			continue
		}
		child := ns
		if prefix != "" {
			child = prefix + "." + ns
		}
		sub.collectBeds(child, out, ancestors)
	}
}

// ResolveBed resolves ref to its disposable R10 bed node. The unqualified form
// matches a LOCAL bed only; the qualified form (`ns.bed`) reaches into an imported
// namespace (an unqualified ref into a namespace would be ambiguous). Returns
// (node, true) when ref names a bed. This is the ONE bed-ref resolver —
// validate, resolve, and run all use it, so a namespaced bed runs exactly like a
// local one.
func (uf *UnifiedFile) ResolveBed(ref string) (DeployNode, bool) {
	if uf == nil || ref == "" {
		return DeployNode{}, false
	}
	node, ok := uf.Beds()[ref]
	return node, ok
}

// Deploys returns every deploy node in the fold, keyed by QUALIFIED name: local
// deploys under their bare name, and every imported namespace's deploys as
// `ns.name` (recursively `nsA.nsB.name`). This is the namespace-aware sibling of
// the raw `Deploy` map: a MERGED-ROOT consumer (a `charly deploy add <ns.bed>`
// resolving against the fold) must find a namespaced deploy as `ns.bed`, exactly
// as Beds() already folds the disposable subset. A qualified key never collides
// with a bare local name, so this is ADDITIVE to the local map.
//
// The guard is the same path-scoped ANCESTOR stack Beds() uses, so a mutual import
// terminates while a shared multi-alias mount still folds at each path.
func (uf *UnifiedFile) Deploys() map[string]DeployNode {
	if uf == nil {
		return nil
	}
	out := map[string]DeployNode{}
	uf.collectDeploys("", out, map[*UnifiedFile]bool{})
	return out
}

func (uf *UnifiedFile) collectDeploys(prefix string, out map[string]DeployNode, ancestors map[*UnifiedFile]bool) {
	if uf == nil || ancestors[uf] {
		return
	}
	ancestors[uf] = true
	defer delete(ancestors, uf)
	for name, node := range uf.Deploy {
		key := name
		// A FOLDED deploy-level member (MemberOf set) is a top-level addressable entry addressed
		// by its BARE name — the Cutover C law (sdk/loaderkit.FoldMembers). The namespace prefix
		// qualifies namespace-scoped entities, but a member's bare address is GLOBAL by
		// construction (the fold rejects cross-scope collisions), so it must not be prefixed.
		// Its `from:` IS namespace-local, so it is still qualified below.
		if prefix != "" && node.MemberOf == "" {
			key = prefix + "." + name
		}
		// Qualify the node's namespace-LOCAL `from:` cross-ref so a merged-root consumer
		// resolves it — plugin-deploy-vm's prepare-venue resolves the node's `from:` as a
		// kind:vm entity, which lives in this namespace as `ns.leaf`. ONLY `from:` is
		// qualified: an `image:` is a box CONFIG ref that doubles as an OCI artifact base
		// (the pod overlay's ExtractMetadata/alias-tag path uses its LEAF name), and the bed
		// root's OWN image: is already qualified by ResolveBedForRoot. Qualifying image: here
		// would break the pod overlay's OCI base resolution (measured: alias-tag exit 125).
		if prefix != "" {
			node.From = qualifyLocalRef(node.From, prefix+".")
		}
		out[key] = node
	}
	for ns, sub := range uf.Namespaces {
		if sub == nil {
			continue
		}
		child := ns
		if prefix != "" {
			child = prefix + "." + ns
		}
		sub.collectDeploys(child, out, ancestors)
	}
}

// BedScope returns the UnifiedFile that OWNS the bed named by qualified ref, plus
// the bed's unqualified leaf name — nil when ref names no bed. An unqualified ref
// (a local bed) returns uf itself. A qualified ref (`ns.bed`, nested `nsA.nsB.bed`)
// descends `uf.Namespaces` along the dot segments. A bed's `from:`/`box:` cross-ref
// resolves WITHIN its owning scope, so this is the resolver a bed validator uses to
// check a namespaced bed's references the same way its own namespace sees them.
func (uf *UnifiedFile) BedScope(ref string) (*UnifiedFile, string) {
	if uf == nil || ref == "" {
		return nil, ""
	}
	if _, ok := uf.Deploy[ref]; ok && uf.Deploy[ref].IsDisposable() && uf.Deploy[ref].MemberOf == "" {
		return uf, ref
	}
	// Descend the dot-qualified namespace path: try the longest namespace prefix
	// first so a nested namespace name containing a dot is not mis-split.
	seg := ref
	for {
		i := strings.LastIndexByte(seg, '.')
		if i < 0 {
			break
		}
		nsPath, leaf := seg[:i], seg[i+1:]
		if sub := uf.namespaceAt(nsPath); sub != nil {
			if node, ok := sub.Deploy[leaf]; ok && node.IsDisposable() && node.MemberOf == "" {
				return sub, leaf
			}
		}
		seg = nsPath
	}
	return nil, ""
}

// ResolveBedForRoot resolves ref to its bed node with every namespace-LOCAL
// cross-reference rewritten to the ROOT-qualified form (`ns.<leaf>`) so a
// MERGED-ROOT consumer resolves it. The bed run sequence drives `charly box build
// <image>`, `charly deploy add <name> <image>`, and `charly vm build <from>` from
// the project ROOT, where a namespaced bed's bare `image:`/`from:` (and the same on
// each member, recursively) does NOT resolve — the owning namespace does. This is
// the runtime sibling of BedScope: validate resolves the bed in its own scope, and
// the run resolves its cross-refs in the root by qualifying them here. A local bed
// (no namespace) has root-scoped refs already and is returned unchanged.
//
// The returned node is a DEEP COPY: ResolveBed returns the stored node by value,
// but its Member entries carry *Deploy pointers into the stored tree, so qualifying
// in place would rewrite the stored members. qualifyBedRefs clones each member node
// before rewriting, leaving the stored Deploy tree untouched — `charly box validate`
// still reads the unqualified authored refs.
func (uf *UnifiedFile) ResolveBedForRoot(ref string) (DeployNode, bool) {
	node, ok := uf.ResolveBed(ref)
	if !ok {
		return DeployNode{}, false
	}
	scope, leaf := uf.BedScope(ref)
	if scope == nil || scope == uf || leaf == "" {
		return node, true
	}
	qualifyBedRefs(&node, ref[:len(ref)-len(leaf)])
	return node, true
}

// qualifyBedRefs rewrites n's namespace-LOCAL cross-refs (from:, image:) and every
// member's, recursively, to the root-qualified form under prefix. The Member slice
// (its backing array is shared by the value copy ResolveBed returns) and every
// member node are CLONED before rewriting, so the stored tree is never mutated.
func qualifyBedRefs(n *DeployNode, prefix string) {
	if n == nil || prefix == "" {
		return
	}
	n.From = qualifyLocalRef(n.From, prefix)
	n.Image = qualifyLocalRef(n.Image, prefix)
	if len(n.Member) == 0 {
		return
	}
	members := make([]Member, len(n.Member))
	copy(members, n.Member)
	n.Member = members
	for i := range n.Member {
		child := n.Member[i].Node
		if child == nil {
			continue
		}
		clone := *child
		qualifyBedRefs(&clone, prefix)
		n.Member[i].Node = &clone
	}
}

// qualifyLocalRef prefixes a bare namespace-local entity ref with prefix. An empty
// ref, an already-qualified ref (a dot), or a non-local ref (a path or a tagged/OCI
// ref, containing `/` or `:`) is returned unchanged — only a bare local name is
// namespace-relative.
func qualifyLocalRef(ref, prefix string) string {
	if ref == "" || prefix == "" || strings.ContainsAny(ref, "./:") {
		return ref
	}
	return prefix + ref
}

// namespaceAt returns the imported namespace subtree at a dot-qualified path
// (`nsA.nsB`), or nil when the path does not resolve.
func (uf *UnifiedFile) namespaceAt(path string) *UnifiedFile {
	cur := uf
	for _, seg := range strings.Split(path, ".") {
		next := cur.Namespaces[seg]
		if next == nil {
			return nil
		}
		cur = next
	}
	return cur
}

// ProjectConfig returns the *Config equivalent of uf (the box config view).
func (uf *UnifiedFile) ProjectConfig() *Config {
	return uf.projectConfigCached(map[*UnifiedFile]*Config{})
}

// projectConfigCached projects uf (and its import namespaces, recursively) into a *Config.
// The pointer-keyed cache breaks an intentional mutual-import cycle (a shared UnifiedFile node —
// e.g. a namespace two projects both import — is projected exactly once).
func (uf *UnifiedFile) projectConfigCached(cache map[*UnifiedFile]*Config) *Config {
	if c, ok := cache[uf]; ok {
		return c
	}
	images := uf.Box
	if images == nil {
		images = BoxMap{}
	}
	c := &Config{
		Default: uf.Default,
		Section: uf.Section,
		Plugin:  uf.Plugin,
		Box:     images,
		Local:   uf.Local(),
		Sidecar: uf.PluginKinds["sidecar"], // opaque bodies; candy/plugin-sidecar resolves them
		// Every plugin kind's opaque bodies, by kind word — what a content kind is asked about
		// (ops.OpContent). The kernel never reads them.
		PluginKinds: uf.PluginKinds,
	}
	cache[uf] = c // cache BEFORE recursing (cycle break)
	if len(uf.Namespaces) > 0 {
		c.Namespaces = make(map[string]*Config, len(uf.Namespaces))
		for ns, sub := range uf.Namespaces {
			c.Namespaces[ns] = sub.projectConfigCached(cache)
		}
	}
	return c
}

// ProjectTemplates decodes the uf.Local/Kubernetes/Pod/VM raw template maps (map[string]json.RawMessage)
// into the resolved kind-template maps validate/check-include/status read. Returns nil when no template
// kind is present. Recurses into uf.Namespaces with the accumulated prefix, so a
// namespace-qualified template ref (`local: <ns>.<tmpl>`, `kind:kubernetes` entity `<ns>.<name>`, …) is visible in
// the envelope too. Purely ADDITIVE (qualified keys never collide with a bare name, since a bare name can
// never contain "."), so every existing root-scoped consumer is unaffected.
//
// This is UnifiedFile's own projection (relocated from loaderkit.ProjectTemplates as a METHOD — the free
// function's name collided with the ProjectTemplates TYPE; it is the sibling of ProjectConfig above).
func (uf *UnifiedFile) ProjectTemplates() *ProjectTemplates {
	t := &ProjectTemplates{}
	fillNamespacedTemplates(uf, "", t, map[*UnifiedFile]bool{})
	if t.Local == nil && t.Kubernetes == nil && t.Kindcluster == nil && t.Pod == nil && t.VM == nil {
		return nil
	}
	return t
}

// ByKind returns t's namespace-qualified template map for kind (nil for an unknown kind or a nil
// receiver). This is the ONE place ProjectTemplates' named fields fold back to a kind-keyed lookup —
// kept here (spec, the shared vocabulary) rather than in the kernel: a kernel caller that needs "the
// template map for THIS kind" stays genuinely kind-blind by keying on the string it already carries
// instead of switching on it itself (host_build_deploy_entity_resolve.go, W0).
func (t *ProjectTemplates) ByKind(kind string) map[string]RawBody {
	if t == nil {
		return nil
	}
	switch kind {
	case "local":
		return t.Local
	case "kubernetes":
		return t.Kubernetes
	case "kindcluster":
		return t.Kindcluster
	case "pod":
		return t.Pod
	case "vm":
		return t.VM
	default:
		return nil
	}
}

// fillNamespacedTemplates recursively copies uf's OWN template maps (qualified by prefix) into t, then
// descends into uf.Namespaces with the accumulated prefix.
//
// The guard is PATH-SCOPED (an ancestor stack), NOT a global visited set: the SAME namespace repo
// can be imported at MULTIPLE alias paths (`charly.arch`, `charly.cachyos.arch`,
// `charly.omarchy.arch` all mount distro-arch). A global pointer-visited set folded only the
// FIRST alias encountered (map-iteration order → nondeterministic) and skipped the rest, so a bed
// in the skipped alias (`charly.arch.check-arch-vm` with `from: arch`) resolved against a scope
// missing its own template. An ancestor stack folds EVERY alias path while still terminating a
// genuine cycle (a namespace that contains itself up the stack).
func fillNamespacedTemplates(uf *UnifiedFile, prefix string, t *ProjectTemplates, ancestors map[*UnifiedFile]bool) {
	if uf == nil || ancestors[uf] {
		return
	}
	ancestors[uf] = true
	defer delete(ancestors, uf)
	// KIND-BLIND copy: the raw template bytes ride into the envelope verbatim as opaque RawBody. The
	// host NEVER decodes them into a concrete <Kind> (that would be per-kind knowledge in the kernel —
	// a boundary-law violation the TestNoConcreteKindInKernel gate catches). The consuming PLUGINS
	// decode a RawBody into the concrete kind they need.
	cp := func(src map[string]json.RawMessage, dst *map[string]RawBody) {
		for name, raw := range src {
			qualified := name
			if prefix != "" {
				qualified = prefix + "." + name
			}
			if *dst == nil {
				*dst = make(map[string]RawBody, len(src))
			}
			(*dst)[qualified] = raw
		}
	}
	cp(uf.Local(), &t.Local)
	cp(uf.Kubernetes(), &t.Kubernetes)
	cp(uf.Kindcluster(), &t.Kindcluster)
	cp(uf.Pod(), &t.Pod)
	cp(uf.VM(), &t.VM)
	for ns, sub := range uf.Namespaces {
		child := ns
		if prefix != "" {
			child = prefix + "." + ns
		}
		fillNamespacedTemplates(sub, child, t, ancestors)
	}
}

// ResolvePluginKindViaPlugin projects uf.PluginKinds[kind] (opaque bodies) into *T value
// envelopes via resolve, a per-body plugin OpResolve leg — the ONE shared loop every "resolve a
// plugin-kind catalog through its OpResolve leg" accessor uses (charly-core's Distros/Builders/
// resolveResources/resolveInits each supply their own registry-coupled resolve
// callback; this loop itself touches no registry). A bad entry is skipped rather than poisoning
// the whole vocabulary.
func ResolvePluginKindViaPlugin[T any](uf *UnifiedFile, kind string, resolve func(json.RawMessage) (*T, error)) map[string]*T {
	if uf == nil {
		return nil
	}
	bodies := uf.PluginKinds[kind]
	if len(bodies) == 0 {
		return nil
	}
	out := make(map[string]*T, len(bodies))
	for name, body := range bodies {
		v, err := resolve(body)
		if err != nil || v == nil {
			continue
		}
		out[name] = v
	}
	return out
}

// DecodePluginKindMap reconstructs the typed name-keyed map[string]*T for a plugin kind from
// uf.PluginKinds[kind] (each body the canonical T JSON the kind plugin's Invoke produced) via a
// PLAIN json.Unmarshal — no plugin OpResolve round-trip, for a kind whose body is already
// self-contained (Builder). Compare ResolvePluginKindViaPlugin above, its sibling for kinds that
// DO need a plugin-side resolve leg. A bad entry is skipped rather than poisoning the whole
// vocabulary. Returns nil when the kind has no entities.
func DecodePluginKindMap[T any](uf *UnifiedFile, kind string) map[string]*T {
	if uf == nil {
		return nil
	}
	bodies := uf.PluginKinds[kind]
	if len(bodies) == 0 {
		return nil
	}
	out := make(map[string]*T, len(bodies))
	for name, body := range bodies {
		var v T
		if err := json.Unmarshal(body, &v); err != nil {
			continue
		}
		out[name] = &v
	}
	return out
}

// ValidationError accumulates project/candy validation error messages (the loader validation
// accumulator, distinct from the richer Diagnostics — a plain []string collector). Relocated from
// loaderkit (resolve_opts.go) with UnifiedFile so the type-only loader-result consumers share ONE
// definition.
type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	if len(e.Errors) == 1 {
		return fmt.Sprintf("validation error: %s", e.Errors[0])
	}
	return fmt.Sprintf("%d validation errors:\n\n  %s", len(e.Errors), strings.Join(e.Errors, "\n  "))
}

// Add adds an error to the collection.
func (e *ValidationError) Add(format string, args ...any) {
	e.Errors = append(e.Errors, fmt.Sprintf(format, args...))
}

// HasErrors returns true if there are any errors.
func (e *ValidationError) HasErrors() bool {
	return len(e.Errors) > 0
}

// CandyCandidate is one fetched materialization of a bare candy ref. The git tag IS the version
// (the schema-versioning removal cutover deleted the per-entity authored `version:`); arbitration
// between materializations runs on this tag. Relocated from loaderkit
// (candy_version.go) as loader-result DATA; the PickCandyVersion ARBITER that consumes it stays in
// loaderkit (it needs kit's semver/CalVer comparison — a mechanism).
type CandyCandidate struct {
	Scanned ScannedCandy
	GitTag  string // fetch coordinate (the @github :vTAG) — the ONLY version
	Source  string // "<repo>@<git-tag>" for warning attribution
	// Referrers lists the SCOPE(s) whose candy closure names this candidate's bare ref — the
	// version rule arbitrates WITHIN a box, and this is the box key the arbiter groups by:
	// "box=<qualified-name>" for a box's own candy closure (a box's authored list UNION every
	// layer its closure reaches, so "≥2 layers inside one box" is one scope), "kind:local=<tpl>"
	// for a kind:local template, "layer=<name>" for a layer reachable from no collected box (its
	// own silent scope), and "box=<deploy>" for a deploy overlay's add_candy: refs (they belong
	// to that deploy's box composition). A bare ref is composed by
	// MANY independent, immutable boxes across the assembled closure; a version difference BETWEEN
	// boxes is NOT a conflict, so a diagnostic fires only when ONE BOX scope's own references name
	// ≥2 distinct tags (spec.ScopeIsBox — a layer/kind:local/empty scope is not conflict-eligible).
	// Without this, every box's legitimate choice merged into one global set and the
	// closure reported thousands of conflicts no single composition ever saw (charly#735 §9, #739).
	Referrers []string
}

// EnvProvideEntry (schema/candy.cue, generated into cue_types_gen.go) is the
// CUE-sourced RESOLVED env-provided entry — relocated from deploykit (provides.go) so
// UnifiedFile.Provides (*ProvidesConfig) lives entirely in spec; deploykit keeps the
// provides PIPELINE (FilterOwnProvides/ResolveTemplate/…), consuming these spec types.
// Its GetName/GetSource satisfy charly's Named interface — hand-written behavior.
func (e EnvProvideEntry) GetName() string   { return e.Name }
func (e EnvProvideEntry) GetSource() string { return e.Source }
