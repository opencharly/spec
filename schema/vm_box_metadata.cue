package schema

// CUE schema for the VM-box metadata contract — the VM-specific half of the OCI-label
// metadata a VM box image carries (cutover plan §2.1: "a VM box is an OCI image whose
// labels carry the VM metadata contract and whose layers carry the disk artifact").
// A VM box image carries the STANDARD #BoxMetadata labels (the shared ai.opencharly.*
// hub) AND, layered ON TOP of them, #VmBoxMetadata — the VM-specific facts pods never
// carry (guest distro/arch, adopted account, firmware, init system, install strategy,
// disk provenance). Runtime-relevant the same way #BoxMetadata is: the box emitter
// bakes it at build time (sdk/deploykit EmitVmBox) and the source-less VM deploy
// (VmCapabilitiesFromLabels) reads it back. CUE-sourced here so the whole VM-box
// resolution reads ONE spec-owned type. `package schema`; concatenated into spec.
//
// R8 (the byte-freeze gate): #VmBoxMetadata IS whole-struct-marshaled into ONE label
// (ai.opencharly.vm.box, spec.LabelVmBox) — like #CapabilityService →
// ai.opencharly.service. Because the label is NEW it has no pre-existing hand-struct
// anchor to freeze, so its json tags ARE the wire contract (required `!` → no
// omitempty, optional `?` → omitempty) — the deploykit reader round-trips this struct
// byte-for-byte through the label.
#VmBoxMetadata: {
	// distro — the guest distro id. Validated against the #DistroID vocabulary (the
	// closed id list the VM sources' `distro:` are checked against) at read time; a
	// plain string here so a future id needs no schema bump (the #DistroID def is
	// @go(-): it generates no Go type, so the field must be a string on the wire).
	distro?: string @go(Distro)
	// arch — the guest architecture (x86_64 | aarch64).
	arch?: string @go(Arch)
	// base_user — the adopted account the box is built around (the cloud_image source
	// adoption pattern: cloud-init's default user the image was prepared with).
	base_user?: string @go(BaseUser)
	// ssh_user — the ssh login user the deploy host connects as.
	ssh_user?: string @go(SSHUser)
	// firmware — the guest firmware mode the box boots under.
	firmware?: or(_vmBoxMetadataFirmwareWord) @go(Firmware)
	// init — the guest init system (systemd).
	init?: string @go(Init)
	// charly_install — how the charly guest agent gets in: auto | scp | skip.
	charly_install?: string @go(CharlyInstall)
	// version — the box's CalVer (v0.<YYYYDDD>.<HHMM>).
	version?: string @go(Version)
	// source — provenance: which #VmSource kind produced the disk artifact and from
	// what. The generic BoxRef resolver (cutover task 4) routes every arm onto its
	// existing primitive from this record.
	source?: #VmBoxSource @go(Source)
	// description — human-facing description of the box.
	description?: string @go(Description)
	// step — the baked check steps (the SAME #LabelStep a #LabeledDescription
	// carries): the acceptance surface `charly check live` walks after a from-box
	// vm: deploy — the VM analog of the pod box's baked plan.
	step?: [...#LabelStep] @go(Step)
}

// #VmBoxSource — provenance of a VM box's artifact: the source kind that produced it
// plus the kind-specific origin reference. The kind space is the arms a VM BOX can be
// built from — (cloud_image | bootc | clone | bootstrap | iso | container_disk) — so
// every arm that emits a box leaves a resolvable provenance record; one arm's fields are
// populated per kind. A #VmSource arm that emits NO box is deliberately absent:
// `imported` tracks an externally-managed disk for lifecycle only (`charly vm build` is a
// no-op), so it can never produce the artifact this record describes.
#VmBoxSource: {
	kind!: or(_vmBoxSourceKindWord) @go(Kind)
	// clone: the source entity the box's disk was cloned from.
	from_vm?: string @go(FromVm)
	// clone: the base snapshot id the clone overlay was created from.
	from_snapshot?: string @go(FromSnapshot)
	// bootc: the candy image ref the disk was installed from.
	box?: string @go(Box)
	// cloud_image | iso: the artifact url the disk was fetched from.
	url?: string @go(URL)
	// container_disk: the OCI artifact ref the file was pulled from.
	image?: string @go(Image)
}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #VmBoxMetadata.firmware
_vmBoxMetadataFirmware: {bios: {}, "uefi-insecure": {}, "uefi-secure": {}} @vocab(spec)
_vmBoxMetadataFirmwareWord: [for w, _ in _vmBoxMetadataFirmware {w}]
// #VmBoxSource.kind
_vmBoxSourceKind: {
	cloud_image: {}
	bootc: {}
	clone: {}
	bootstrap: {}
	iso: {}
	container_disk: {}
} @vocab(spec)
_vmBoxSourceKindWord: [for w, _ in _vmBoxSourceKind {w}]
