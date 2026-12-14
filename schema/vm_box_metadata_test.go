package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// vmBoxDef returns a shipped def, failing the test when it is absent.
func vmBoxDef(t *testing.T, name string) cue.Value {
	t.Helper()

	def := compileShipped(t).LookupPath(cue.ParsePath(name))
	if !def.Exists() {
		t.Fatalf("%s is not defined in the shipped schema", name)
	}

	return def
}

// accept asserts that a document validates against the def AND is complete — the
// completeness half is what makes the gate able to fail: plain Validate() treats a
// missing required field as incomplete rather than erroneous.
func accept(t *testing.T, def cue.Value, body string) {
	t.Helper()

	if err := cuecontext.New().CompileString(body).Unify(def).Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("a valid document was rejected: %v", err)
	}
}

// reject asserts that a document does NOT validate — the closed / enum half.
func reject(t *testing.T, def cue.Value, body, why string) {
	t.Helper()

	if err := cuecontext.New().CompileString(body).Unify(def).Validate(); err == nil {
		t.Fatalf("%s", why)
	}
}

// TestVmBoxSource_Arms gates the closed set of source arms a VM box records.
func TestVmBoxSource_Arms(t *testing.T) {
	def := vmBoxDef(t, "#VmBoxSource")

	for _, body := range []string{
		`{kind: "cloud_image", url: "https://example.invalid/arch.qcow2"}`,
		`{kind: "iso", url: "https://example.invalid/omarchy.iso"}`,
		`{kind: "bootc", box: "ghcr.io/opencharly/omarchy-boot:v1"}`,
		`{kind: "clone", from_vm: "base", from_snapshot: "snap1"}`,
		`{kind: "bootstrap"}`,
		`{kind: "container_disk", image: "quay.io/example/vmbox:v1"}`,
	} {
		accept(t, def, body)
	}

	reject(t, def, `{kind: "rootfs"}`, "a source kind outside the set must be refused (the enum is closed)")
}

// TestVmBoxMetadata_DiskBoxParses gates the record a disk box carries.
func TestVmBoxMetadata_DiskBoxParses(t *testing.T) {
	accept(t, vmBoxDef(t, "#VmBoxMetadata"), `{
	distro: "arch"
	arch: "x86_64"
	firmware: "uefi-insecure"
	source: {kind: "cloud_image", url: "https://example.invalid/arch.qcow2"}
}`)
}
