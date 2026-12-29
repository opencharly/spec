// Hand-written union / shorthand types for the generated `spec` package.
//
// `cue exp gengotypes` degrades every CUE disjunction to `any` / `map[string]any`
// / an empty struct (the Go type system cannot express a disjunction). For the
// handful of schema defs whose Go shape charly relies on, the matching CUE def
// is annotated `@go(-)` in schema/*.cue (suppressing the lossy generated
// type) and the faithful type is hand-written HERE, in the SAME package, so the
// generated structs reference these by name. These are ported from the
// hand-written charly param types (the source of truth named in each comment);
// keep them in lockstep until WF-B repoints package main onto this package.
//
// STANDALONE: this package builds on its own (`go build ./spec/...`) and
// reaches into NO package-main symbol — every method here is self-contained.
package spec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"go.yaml.in/yaml/v4"
)

// StrMap is the Go shape of #StrMap (`{[string]: #StrVal}`). charly decodes every
// env / var / parameter / oci_label map into map[string]string — the YAML decoder coerces
// an unquoted scalar (`PORT: 8080`) to its literal text, so the map stays
// string→string. Source: the StrMap usage across charly/*.go.
type StrMap = map[string]string

// ---------------------------------------------------------------------------
// Matcher — #Matcher: exactly one comparison (D-VERB-3).
// ---------------------------------------------------------------------------

// Matcher is one comparison, written as a one-key map: {equals: X}, {contains: S},
// {matches: R}, {not: M}, {json: {path: P, match: M}}, {lt: N}, {le: N}, {gt: N},
// {ge: N}. Op is the key; the field its value lives in follows from the key. The
// zero Matcher is an absent one.
type Matcher struct {
	Op     string
	Scalar any        // equals
	Text   string     // contains, matches
	Number float64    // lt, le, gt, ge
	Not    *Matcher   // not
	Path   *JSONMatch // json
}

// JSONMatch applies a matcher at a dotted path of a JSON document; without a
// matcher the path must exist.
type JSONMatch struct {
	Path  string   `yaml:"path" json:"path"`
	Match *Matcher `yaml:"match,omitempty" json:"match,omitempty"`
}

// operand returns the value the comparison's key carries.
func (m Matcher) operand() (any, error) {
	switch m.Op {
	case "equals":
		return m.Scalar, nil
	case "contains", "matches":
		return m.Text, nil
	case "lt", "le", "gt", "ge":
		return m.Number, nil
	case "not":
		return m.Not, nil
	case "json":
		return m.Path, nil
	}
	return nil, fmt.Errorf("unsupported matcher %q", m.Op)
}

// MarshalYAML emits the authored one-key map.
func (m Matcher) MarshalYAML() (any, error) {
	if m.Op == "" {
		return nil, nil
	}
	v, err := m.operand()
	if err != nil {
		return nil, err
	}
	return map[string]any{m.Op: v}, nil
}

// MarshalJSON emits the authored one-key map, and `null` for the zero matcher.
func (m Matcher) MarshalJSON() ([]byte, error) {
	v, err := m.MarshalYAML()
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// UnmarshalJSON reads the one-key map; `null` is the zero matcher.
func (m *Matcher) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("a matcher is one comparison, written as a one-key map: %w", err)
	}
	if raw == nil {
		*m = Matcher{}
		return nil
	}
	if len(raw) != 1 {
		return fmt.Errorf("a matcher is exactly one comparison, got %d keys", len(raw))
	}
	for op, value := range raw {
		return m.decode(op, value)
	}
	return nil
}

func (m *Matcher) decode(op string, value json.RawMessage) error {
	out := Matcher{Op: op}
	var into any
	switch op {
	case "equals":
		into = &out.Scalar
	case "contains", "matches":
		into = &out.Text
	case "lt", "le", "gt", "ge":
		into = &out.Number
	case "not":
		into = &out.Not
	case "json":
		into = &out.Path
	default:
		return fmt.Errorf("unsupported matcher %q", op)
	}
	if string(bytes.TrimSpace(value)) == "null" {
		return fmt.Errorf("matcher %q needs a value", op)
	}
	if err := json.Unmarshal(value, into); err != nil {
		return fmt.Errorf("matcher %q: %w", op, err)
	}
	*m = out
	return nil
}

// UnmarshalYAML reads the same one-key map the JSON path does.
func (m *Matcher) UnmarshalYAML(value *yaml.Node) error {
	var raw any
	if err := value.Decode(&raw); err != nil {
		return err
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	return m.UnmarshalJSON(data)
}

// UnmarshalJSON reads both forms of #AddressChecks, one comparison and a list of them, into a list.
func (c *AddressChecks) UnmarshalJSON(data []byte) error {
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return json.Unmarshal(data, (*[]Matcher)(c))
	}
	*c = make(AddressChecks, 1)
	return json.Unmarshal(data, &(*c)[0])
}

// ---------------------------------------------------------------------------
// VmSource / VmSsh — #VmSource / #VmSsh. VmSource is the flat
// discriminated-union source; VmSsh references the generated VmKeyInjection.
// ---------------------------------------------------------------------------

// VmSource is the discriminated-union source for a VM disk image (Kind selects
// the active branch: cloud_image / bootc / clone / imported / bootstrap / iso /
// container_disk).
type VmSource struct {
	Kind             string     `yaml:"kind" json:"kind"`
	URL              string     `yaml:"url,omitempty" json:"url,omitempty"`
	Checksum         VmChecksum `yaml:"checksum,omitempty" json:"checksum,omitempty,omitzero"`
	Cache            string     `yaml:"cache,omitempty" json:"cache,omitempty"`
	BaseUser         string     `yaml:"base_user,omitempty" json:"base_user,omitempty"`
	Box              string     `yaml:"box,omitempty" json:"box,omitempty"`
	Transport        string     `yaml:"transport,omitempty" json:"transport,omitempty"`
	Rootfs           string     `yaml:"rootfs,omitempty" json:"rootfs,omitempty"`
	RootSize         string     `yaml:"root_size,omitempty" json:"root_size,omitempty"`
	KernelArgs       string     `yaml:"kernel_args,omitempty" json:"kernel_args,omitempty"`
	FromVm           string     `yaml:"from_vm,omitempty" json:"from_vm,omitempty"`
	FromSnapshot     string     `yaml:"from_snapshot,omitempty" json:"from_snapshot,omitempty"`
	CloudInitClean   bool       `yaml:"cloud_init_clean,omitempty" json:"cloud_init_clean,omitempty"`
	LibvirtName      string     `yaml:"libvirt_name,omitempty" json:"libvirt_name,omitempty"`
	DiskPath         string     `yaml:"disk_path,omitempty" json:"disk_path,omitempty"`
	DiskFormat       string     `yaml:"disk_format,omitempty" json:"disk_format,omitempty"`
	AdoptedAt        string     `yaml:"adopted_at,omitempty" json:"adopted_at,omitempty"`
	LastSyncedAt     string     `yaml:"last_synced_at,omitempty" json:"last_synced_at,omitempty"`
	Builder          string     `yaml:"builder,omitempty" json:"builder,omitempty"`
	BuilderImage     string     `yaml:"builder_image,omitempty" json:"builder_image,omitempty"`
	Distro           string     `yaml:"distro,omitempty" json:"distro,omitempty"`
	Package          []string   `yaml:"package,omitempty" json:"package,omitempty"`
	BootstrapArch    string     `yaml:"bootstrap_arch,omitempty" json:"bootstrap_arch,omitempty"`
	BootstrapVariant string     `yaml:"bootstrap_variant,omitempty" json:"bootstrap_variant,omitempty"`

	// container_disk arm. Image is the OCI artifact carrying a bootable guest disk
	// (KubeVirt containerDisk: the disk lives in a layer, by default /disk/disk.img);
	// DiskPathInImage overrides that in-image path. charly pulls the layer, extracts
	// the disk, and boots it through the unchanged libvirt/qemu path.
	Image           string `yaml:"image,omitempty" json:"image,omitempty"`
	DiskPathInImage string `yaml:"disk_path_in_image,omitempty" json:"disk_path_in_image,omitempty"`

	// iso arm. Installer carries the unattended-install ANSWERS; the distro owns the
	// FORMAT that renders them (Distro.Installer / #DistroInstaller).
	Installer *VmInstaller `yaml:"installer,omitempty" json:"installer,omitempty"`
}

// VmSsh is the guest SSH access config; the host port ssh is reached on is the `ssh` endpoint's
// publication (D-PUB-1). KeyInjection references the generated VmKeyInjection.
type VmSsh struct {
	User         string          `yaml:"user,omitempty" json:"user,omitempty"`
	KeySource    string          `yaml:"key_source,omitempty" json:"key_source,omitempty"`
	KeyInjection *VmKeyInjection `yaml:"key_injection,omitempty" json:"key_injection,omitempty"`
}

// ---------------------------------------------------------------------------
// LibvirtHostdev — #LibvirtHostdev (libvirt_yaml.go). The `if type=="pci"`
// source-redefine degrades the generated def to `any`.
// ---------------------------------------------------------------------------
type LibvirtHostdev struct {
	Type    string            `yaml:"type" json:"type"`
	Mode    string            `yaml:"mode,omitempty" json:"mode,omitempty"`
	Managed string            `yaml:"managed,omitempty" json:"managed,omitempty"`
	Source  map[string]string `yaml:"source" json:"source"`
	ROM     map[string]string `yaml:"rom,omitempty" json:"rom,omitempty"`
	Driver  map[string]string `yaml:"driver,omitempty" json:"driver,omitempty"`
}

// ---------------------------------------------------------------------------
// LibvirtGraphicsListen / LibvirtGraphicsListeners — #LibvirtListen
// (libvirt_yaml_listen.go). scalar | map | list of listeners.
// ---------------------------------------------------------------------------
type LibvirtGraphicsListen struct {
	Type    string `yaml:"type,omitempty" json:"type,omitempty"`
	Address string `yaml:"address,omitempty" json:"address,omitempty"`
	Network string `yaml:"network,omitempty" json:"network,omitempty"`
	Socket  string `yaml:"socket,omitempty" json:"socket,omitempty"`
}

// LibvirtGraphicsListeners is the YAML-shaped list of listeners for one
// <graphics> element.
type LibvirtGraphicsListeners []LibvirtGraphicsListen

// First returns the first listener, or the zero value if empty.
func (ll LibvirtGraphicsListeners) First() LibvirtGraphicsListen {
	if len(ll) == 0 {
		return LibvirtGraphicsListen{}
	}
	return ll[0]
}

// UnmarshalJSON accepts the three interchangeable listen shapes on the JSON read
// path (the opaque substrate-decode path a de-typed vm body takes): a bare
// scalar address ("127.0.0.1" → one type:address listener), a single object, or
// a list of objects. The YAML read path decodes the same three via
// cue.Value.Decode running THIS method (the Matcher/PortScope self-decoding
// strategy), so ONE decoder now serves both paths (R3) — replacing the former
// charly-side expandLibvirtListenersNode YAML expander.
func (ll *LibvirtGraphicsListeners) UnmarshalJSON(data []byte) error {
	s := bytes.TrimSpace(data)
	if len(s) == 0 || string(s) == "null" {
		*ll = nil
		return nil
	}
	switch s[0] {
	case '"': // scalar address shorthand
		var addr string
		if err := json.Unmarshal(data, &addr); err != nil {
			return err
		}
		*ll = LibvirtGraphicsListeners{{Type: "address", Address: addr}}
		return nil
	case '[': // explicit list
		var list []LibvirtGraphicsListen
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		*ll = inferListenTypes(list)
		return nil
	case '{': // single object
		var one LibvirtGraphicsListen
		if err := json.Unmarshal(data, &one); err != nil {
			return err
		}
		*ll = inferListenTypes([]LibvirtGraphicsListen{one})
		return nil
	}
	return fmt.Errorf("listen: expected address string, object, or list, got %s", s)
}

// inferListenTypes fills an empty Type from the present field (address→address,
// network→network, socket→socket), matching the former YAML expander's
// inference so both read paths produce identical listeners.
func inferListenTypes(list []LibvirtGraphicsListen) LibvirtGraphicsListeners {
	for i := range list {
		if list[i].Type != "" {
			continue
		}
		switch {
		case list[i].Address != "":
			list[i].Type = "address"
		case list[i].Network != "":
			list[i].Type = "network"
		case list[i].Socket != "":
			list[i].Type = "socket"
		}
	}
	return LibvirtGraphicsListeners(list)
}

// ---------------------------------------------------------------------------
// PortScope / TunnelYAML — #PortScope / #Tunnel (tunnel.go).
// ---------------------------------------------------------------------------

// PortScope handles three YAML forms for public/private port specification:
// "all" → All; [443, 8443] → Ports; {18789: "host"} → PortMap.
type PortScope struct {
	All     bool
	Ports   []int
	PortMap map[int]string // port → hostname (cloudflare only)
}

func (p *PortScope) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		if value.Value == "all" {
			p.All = true
			return nil
		}
		return fmt.Errorf("expected 'all', port list, or port map, got %q", value.Value)
	case yaml.SequenceNode:
		return value.Decode(&p.Ports)
	case yaml.MappingNode:
		p.PortMap = make(map[int]string)
		return value.Decode(&p.PortMap)
	}
	return fmt.Errorf("unexpected YAML node type for port scope")
}

func (p PortScope) MarshalJSON() ([]byte, error) {
	if p.All {
		return json.Marshal("all")
	}
	if len(p.PortMap) > 0 {
		return json.Marshal(p.PortMap)
	}
	if len(p.Ports) > 0 {
		return json.Marshal(p.Ports)
	}
	return []byte("null"), nil
}

func (p PortScope) MarshalYAML() (any, error) { //nolint:unparam // error return kept for interface/API stability
	if p.All {
		return "all", nil
	}
	if len(p.PortMap) > 0 {
		return p.PortMap, nil
	}
	if len(p.Ports) > 0 {
		return p.Ports, nil
	}
	return nil, nil
}

func (p *PortScope) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	var s string
	if json.Unmarshal(data, &s) == nil && s == "all" {
		p.All = true
		return nil
	}
	var ports []int
	if json.Unmarshal(data, &ports) == nil {
		p.Ports = ports
		return nil
	}
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err == nil {
		p.PortMap = make(map[int]string, len(raw))
		for k, v := range raw {
			port, err := strconv.Atoi(k)
			if err != nil {
				return fmt.Errorf("invalid port number %q in port map: %w", k, err)
			}
			p.PortMap[port] = v
		}
		return nil
	}
	return fmt.Errorf("cannot unmarshal port scope from JSON: %s", string(data))
}

func (p PortScope) IsZero() bool {
	return !p.All && len(p.Ports) == 0 && len(p.PortMap) == 0
}

// TunnelYAML supports both bare string and expanded form (the `tunnel:` field).
type TunnelYAML struct {
	Provider string    `yaml:"provider" json:"provider"`
	Tunnel   string    `yaml:"tunnel,omitempty" json:"tunnel,omitempty"`
	Public   PortScope `yaml:"public,omitempty" json:"public"`
	Private  PortScope `yaml:"private,omitempty" json:"private"`
}

// ---------------------------------------------------------------------------
// PreemptibleConfig — #Preemptible (schema/deploy.cue).
// ---------------------------------------------------------------------------

// PreemptibleConfig is the HOLDER side of the resource-arbitration axis.
type PreemptibleConfig struct {
	Holds   []string `yaml:"holds,omitempty" json:"holds,omitempty"`
	Stop    string   `yaml:"stop,omitempty" json:"stop,omitempty"`
	Restore string   `yaml:"restore,omitempty" json:"restore,omitempty"`
}

// ---------------------------------------------------------------------------
// numberOrAuto — the one decoder of a scalar that is a bounded number or `auto`, shared by
// #Publication.port (PublicationPort) and #BuildSection.action_concurrency (ActionConcurrency).
// ---------------------------------------------------------------------------

// numberOrAuto is a number in [1, max] or `auto`; the zero value is neither (the field is absent).
type numberOrAuto struct {
	n    int
	auto bool
}

func (v *numberOrAuto) set(raw string, max int, what string) error {
	if raw == "auto" {
		*v = numberOrAuto{auto: true}
		return nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 || n > max {
		return fmt.Errorf("%s %q: want a number from 1 to %d, or `auto`", what, raw, max)
	}
	*v = numberOrAuto{n: n}
	return nil
}

func (v *numberOrAuto) unmarshalYAML(value *yaml.Node, max int, what string) error {
	if value.Kind == yaml.ScalarNode && value.Tag == "!!null" {
		*v = numberOrAuto{}
		return nil
	}
	if value.Kind != yaml.ScalarNode {
		return fmt.Errorf("%s: want a number or `auto`", what)
	}
	return v.set(value.Value, max, what)
}

func (v *numberOrAuto) unmarshalJSON(b []byte, max int, what string) error {
	if string(b) == "null" {
		*v = numberOrAuto{}
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		return v.set(s, max, what)
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("%s: want a number or `auto`", what)
	}
	return v.set(strconv.Itoa(n), max, what)
}

func (v numberOrAuto) value() any {
	switch {
	case v.auto:
		return "auto"
	case v.n > 0:
		return v.n
	}
	return nil
}

// ---------------------------------------------------------------------------
// PublicationPort — #Publication.port (DESIGN D-PUB-1, D-PUB-3).
// ---------------------------------------------------------------------------

// PublicationPort is the host side of one publication: a pinned port number or `auto` (a free
// port leased at every realization). #Publication.port is a *PublicationPort, and nil is the
// derived form (a port derived from the deployment's identity within the local document's
// port_range), so a derived publication is omitted when written back, never emitted as null.
type PublicationPort struct {
	Pinned int  // a pinned host port; 0 when not pinned
	Auto   bool // `auto`
}

// IsDerived reports whether the publication names no port, so one is derived (D-PUB-3). It is
// nil-safe: a nil port is the derived form.
func (p *PublicationPort) IsDerived() bool { return p == nil || (p.Pinned == 0 && !p.Auto) }

func (p *PublicationPort) from(v numberOrAuto) { *p = PublicationPort{Pinned: v.n, Auto: v.auto} }

func (p *PublicationPort) UnmarshalYAML(value *yaml.Node) error {
	var v numberOrAuto
	if err := v.unmarshalYAML(value, 65535, "publish port"); err != nil {
		return err
	}
	p.from(v)
	return nil
}

func (p *PublicationPort) UnmarshalJSON(b []byte) error {
	var v numberOrAuto
	if err := v.unmarshalJSON(b, 65535, "publish port"); err != nil {
		return err
	}
	p.from(v)
	return nil
}

func (p PublicationPort) MarshalJSON() ([]byte, error) {
	return json.Marshal(numberOrAuto{n: p.Pinned, auto: p.Auto}.value())
}

func (p PublicationPort) MarshalYAML() (any, error) {
	return numberOrAuto{n: p.Pinned, auto: p.Auto}.value(), nil
}

// ---------------------------------------------------------------------------
// ActionConcurrency — #BuildSection.action_concurrency (DESIGN D-STORE-15).
// ---------------------------------------------------------------------------

// ActionConcurrency is how many IR actions of one build run at once: a count, or `auto` (the
// host's CPU count, at most the section's action_concurrency_limit). nil is absent, so the build
// plugin's own default applies.
type ActionConcurrency struct {
	Count int  // a pinned count; 0 when `auto`
	Auto  bool // `auto`
}

func (a *ActionConcurrency) from(v numberOrAuto) { *a = ActionConcurrency{Count: v.n, Auto: v.auto} }

func (a *ActionConcurrency) UnmarshalYAML(value *yaml.Node) error {
	var v numberOrAuto
	if err := v.unmarshalYAML(value, math.MaxInt32, "action_concurrency"); err != nil {
		return err
	}
	a.from(v)
	return nil
}

func (a *ActionConcurrency) UnmarshalJSON(b []byte) error {
	var v numberOrAuto
	if err := v.unmarshalJSON(b, math.MaxInt32, "action_concurrency"); err != nil {
		return err
	}
	a.from(v)
	return nil
}

func (a ActionConcurrency) MarshalJSON() ([]byte, error) {
	return json.Marshal(numberOrAuto{n: a.Count, auto: a.Auto}.value())
}

func (a ActionConcurrency) MarshalYAML() (any, error) {
	return numberOrAuto{n: a.Count, auto: a.Auto}.value(), nil
}

// ── what `realize` answers (schema/deployment_kind.cue) ──

// RealizeOutputWire is the Go shape of #RealizeOutput: a deployment answers its Venue, a volume its
// Volume (D-VOL-8). Exactly one is set.
type RealizeOutputWire struct {
	Venue  VenueOutput  `yaml:"venue,omitempty" json:"venue,omitempty"`
	Volume *VolumePlace `yaml:"volume,omitempty" json:"volume,omitempty"`
}

// VolumePlaceWire is the Go shape of #VolumePlace: the directory that holds a volume's files, or the
// name its engine keeps it under (D-VOL-8). Exactly one is set.
type VolumePlaceWire struct {
	Directory    Directory `yaml:"directory,omitempty" json:"directory,omitempty"`
	EngineVolume Text      `yaml:"engine_volume,omitempty" json:"engine_volume,omitempty"`
}

// CopyRequest is the Go shape of #CopyRequest: a copy a command asks core for (D-VENUE-1). Exactly one
// of Into and From is set, a path in the deployment: Into unpacks the call's stream there, From sends
// what is there.
type CopyRequest struct {
	Identity Ref     `yaml:"identity" json:"identity"`
	Into     AbsPath `yaml:"into,omitempty" json:"into,omitempty"`
	From     AbsPath `yaml:"from,omitempty" json:"from,omitempty"`
}

// CopyInput is the Go shape of #CopyInput: the copy as its driver receives it, with the node.
type CopyInput struct {
	Identity  Ref                 `yaml:"identity" json:"identity"`
	Body      Opaque              `yaml:"body" json:"body"`
	Reference map[string]Resolved `yaml:"reference" json:"reference"`
	Into      AbsPath             `yaml:"into,omitempty" json:"into,omitempty"`
	From      AbsPath             `yaml:"from,omitempty" json:"from,omitempty"`
}

// ── the host service's keyed alternatives (schema/store.cue) ──
//
// #StoreKey, #StoreValue, #PutInput and #DeleteInput are each a disjunction of one-key structs
// (`{content!: …} | {state!: …} | …`), so each gets ONE struct here with one optional field per
// `_store` row, named by its def's @go(…,type=…). Which ONE field is set is the CUE def's job: the
// JSON a plugin sends is validated against #StoreKey / #StoreValue / #PutInput / #DeleteInput, which admit exactly
// one store per message. A row added to `_store` without its field here fails
// TestStoreWireCoversEveryStore.

// StoreKeyWire is the Go shape of #StoreKey: the `get` input, naming one store by its key.
type StoreKeyWire struct {
	Record  Name   `yaml:"record,omitempty" json:"record,omitempty"`
	Content Digest `yaml:"content,omitempty" json:"content,omitempty"`
	// Artifact is the digest of an #ArtifactRef (D-PROTO-22).
	Artifact Digest    `yaml:"artifact,omitempty" json:"artifact,omitempty"`
	State    *StateKey `yaml:"state,omitempty" json:"state,omitempty"`
	Secret   Name      `yaml:"secret,omitempty" json:"secret,omitempty"`
	// Config is the caller's own configuration section; its key is the empty struct,
	// so presence is the whole key.
	Config *struct{} `yaml:"config,omitempty" json:"config,omitempty"`
	// Grant names the deployment whose host needs and uses are asked for (D-VAL-31).
	Grant *GrantKey `yaml:"grant,omitempty" json:"grant,omitempty"`
	// Publication names the deployment whose published addresses are asked for (D-PUB-4).
	Publication *GrantKey `yaml:"publication,omitempty" json:"publication,omitempty"`
	// Document's key is the empty struct too: the store answers for the call's own project (D-PROTO-17).
	Document *struct{} `yaml:"document,omitempty" json:"document,omitempty"`
	// Node names the kinds whose nodes are asked for (D-PROTO-21).
	Node *NodeKey `yaml:"node,omitempty" json:"node,omitempty"`
	// Command's key is the empty struct too: the store answers for every command of the call (D-PROTO-25).
	Command *struct{} `yaml:"command,omitempty" json:"command,omitempty"`
	// Release names the repository whose newest CalVer release is asked for (D-PROTO-18).
	Release Repo `yaml:"release,omitempty" json:"release,omitempty"`
	// HostPath is the host path whose directory is asked for (D-PROTO-24).
	HostPath HostPath `yaml:"host_path,omitempty" json:"host_path,omitempty"`
	// LocalDocument's key is the empty struct: a machine has one local document (D-PROTO-19).
	LocalDocument *struct{} `yaml:"local_document,omitempty" json:"local_document,omitempty"`
	// PluginPackage's key is the empty struct: the answer has each plugin D-STORE-9 names (D-PROTO-23).
	PluginPackage *struct{} `yaml:"plugin_package,omitempty" json:"plugin_package,omitempty"`
}

// StoreValueWire is the Go shape of #StoreValue: the `get` output, the entry keyed by its store.
type StoreValueWire struct {
	Record  *Opaque `yaml:"record,omitempty" json:"record,omitempty"`
	Content *Base64 `yaml:"content,omitempty" json:"content,omitempty"`
	// Artifact is the directory that holds a built image or disk (D-PROTO-22).
	Artifact Directory `yaml:"artifact,omitempty" json:"artifact,omitempty"`
	// State and Config are POINTERS so an empty record (`{}`) is still a present arm: a plain map
	// with omitempty drops an empty value on encode, and the decoder then sees no arm at all.
	State *Opaque `yaml:"state,omitempty" json:"state,omitempty"`
	// Secret is a POINTER so an empty secret is still a present arm.
	Secret *Base64 `yaml:"secret,omitempty" json:"secret,omitempty"`
	Config *Opaque `yaml:"config,omitempty" json:"config,omitempty"`
	// Grant is what the driver of the deployment grants of its host needs and uses, and what it cannot (D-VAL-31).
	Grant *GrantReport `yaml:"grant,omitempty" json:"grant,omitempty"`
	// Publication is a POINTER so an empty set, a deployment that publishes nothing or is not realized, is still a
	// present arm (D-PUB-4).
	Publication *PublicationSet `yaml:"publication,omitempty" json:"publication,omitempty"`
	// Document is a POINTER so an empty list is still a present arm.
	Document *[]DocumentReport `yaml:"document,omitempty" json:"document,omitempty"`
	// Node is a POINTER so an empty set, a load without a node of the kinds, is still a present arm.
	Node *NodeSet `yaml:"node,omitempty" json:"node,omitempty"`
	// Command is a POINTER so an empty list is still a present arm.
	Command *[]CommandReport `yaml:"command,omitempty" json:"command,omitempty"`
	Release Release          `yaml:"release,omitempty" json:"release,omitempty"`
	// HostPath is the directory the asked host path stands for on the host core runs on (D-PROTO-24).
	HostPath Directory `yaml:"host_path,omitempty" json:"host_path,omitempty"`
	// LocalDocument is the whole local document with the digest of its content (D-PROTO-19).
	LocalDocument *LocalDocument `yaml:"local_document,omitempty" json:"local_document,omitempty"`
	// PluginPackage is a POINTER so a host without a plugin is still a present arm (D-PROTO-23).
	PluginPackage *PluginPackageSet `yaml:"plugin_package,omitempty" json:"plugin_package,omitempty"`
}

// DocumentReport is the Go shape of #DocumentReport (schema/document_report.cue, D-PROTO-17): one
// document of the call's project. Exactly one of Reference and Error is set; a refused document has
// Error, and Node holds the nodes read from it. Reference is a POINTER so a document that names no
// repository still carries its arm.
type DocumentReport struct {
	File      RelPath           `yaml:"file" json:"file"`
	Node      []NodePlace       `yaml:"node" json:"node"`
	Reference *[]ReferencePlace `yaml:"reference,omitempty" json:"reference,omitempty"`
	Error     *Error            `yaml:"error,omitempty" json:"error,omitempty"`
}

// ReferencePlace is the Go shape of #ReferencePlace: where a document writes a repository
// reference. Exactly one of Tag and Rev is set, as the document writes it; Override is the path that
// replaces the repository (D-REF-9). Line and Column count from 1.
type ReferencePlace struct {
	Repo     Repo          `yaml:"repo" json:"repo"`
	Tag      RepositoryTag `yaml:"tag,omitempty" json:"tag,omitempty"`
	Rev      Rev           `yaml:"rev,omitempty" json:"rev,omitempty"`
	Override Directory     `yaml:"override,omitempty" json:"override,omitempty"`
	Line     Line          `yaml:"line" json:"line"`
	Column   Line          `yaml:"column" json:"column"`
}

// PutInputWire is the Go shape of #PutInput: a put names its store by the value it writes, and
// carries the key unless the store is content-addressed. `config` has no arm: a plugin never writes
// it (`put: false`, D-STORE-2).
type PutInputWire struct {
	Record  *Opaque `yaml:"record,omitempty" json:"record,omitempty"`
	Content *Base64 `yaml:"content,omitempty" json:"content,omitempty"`
	// Artifact is the directory that holds a built image or disk (D-PROTO-22).
	Artifact Directory `yaml:"artifact,omitempty" json:"artifact,omitempty"`
	// State is a POINTER so an empty record (`{}`) is still a present arm (see StoreValueWire).
	State *Opaque `yaml:"state,omitempty" json:"state,omitempty"`
	// Secret is a POINTER so an empty secret is still a present arm.
	Secret *Base64 `yaml:"secret,omitempty" json:"secret,omitempty"`
	// LocalDocument replaces the whole local document; its Read is the digest a `get` returned (D-PROTO-19).
	LocalDocument *LocalDocument `yaml:"local_document,omitempty" json:"local_document,omitempty"`
	// Key is the entry's key for a non-addressed store: a #StateKey (an object) for `state`, a #Name
	// (a string) for `secret`. Its shape is chosen by which value arm is set, so it is untyped here;
	// the #PutInput def validates it.
	Key any `yaml:"key,omitempty" json:"key,omitempty"`
}

// DeleteInputWire is the Go shape of #DeleteInput: the entry a `delete` removes, named by its store
// and key as in a `get`. Only a store a plugin may list has an arm (D-PROTO-20).
type DeleteInputWire struct {
	Record Name `yaml:"record,omitempty" json:"record,omitempty"`
	Secret Name `yaml:"secret,omitempty" json:"secret,omitempty"`
}

// ---------------------------------------------------------------------------
// CheckOn — #CheckOn (schema/00_common.cue, D-CHK-1, D-VERB-3). Exactly one arm is
// set: Host (non-nil) runs a check in the host venue, Node names the box or
// deployment whose check instance it runs in. The CUE gate (#CheckOnAlt's or())
// enforces exactly-one and closedness; gengotypes would degrade the disjunction to
// map[string]any, so the faithful shape is written here.
// ---------------------------------------------------------------------------

// CheckOn is one entry of a candy's `on:`, and a check step's `on:`.
type CheckOn struct {
	Host *struct{} `yaml:"host,omitempty" json:"host,omitempty"`
	Node Ref       `yaml:"node,omitempty" json:"node,omitempty"`
}

// StreamWire is one #Stream message (D-PROTO-10): exactly one arm.
type StreamWire struct {
	Chunk  *StreamChunk  `yaml:"chunk,omitempty" json:"chunk,omitempty"`
	Resize *StreamResize `yaml:"resize,omitempty" json:"resize,omitempty"`
	Exit   *StreamExit   `yaml:"exit,omitempty" json:"exit,omitempty"`
}
