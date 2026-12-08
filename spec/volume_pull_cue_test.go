package spec

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// validateDef unifies a concrete value against a schema definition and validates it. It returns
// the validation error (nil when the value is accepted), through the same concatenation the
// runtime ships (loadVmSchema compiles `schema/`, R3's one concatenation contract).
func validateDef(t *testing.T, schema cue.Value, def, val string) error {
	t.Helper()
	d := schema.LookupPath(cue.ParsePath(def))
	if err := d.Err(); err != nil {
		t.Fatalf("look up %s: %v", def, err)
	}
	return d.Unify(cuecontext.New().CompileString(val)).Validate(cue.Concrete(true))
}

// TestPullShape exercises D-PULL-1's #Pull (the #PullAlt union). Each of the three arms is
// accepted; a two-key entry, an unknown key, a missing required key, or a malformed sha256 is
// refused. Without #Pull this test cannot compile its lookup; with the arm fields loosened, the
// reject cases below stop rejecting.
func TestPullShape(t *testing.T) {
	schema := loadVmSchema(t)
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name   string
		val    string
		reject bool
	}{
		// url: a download, optionally pinned, credentialed and extracted.
		{"url", `{url: "https://example.com/model.bin", sha256: "` + sha + `", to: "models", extract: true}`, false},
		{"url pinned by a secret", `{url: "https://example.com/x", secret: "hf-token"}`, false},
		// command: a tool of the box, with its guard and its ordering.
		{"command", `{command: "ollama pull llama3", guard: {creates: "/data/models/llama3"}}`, false},
		{"command with after, background and timeout", `{command: "ollama pull llama3", guard: {unless: "test -d /data/llama3"}, after: ["ollama"], background: true, timeout: "10m"}`, false},
		// source: a pinned source placed under a sub-path.
		{"source", `{source: "ollama", to: "models"}`, false},

		// exactly one arm, and only its own fields.
		{"two arms", `{url: "https://example.com/x", command: "true"}`, true},
		{"an unknown key", `{url: "https://example.com/x", bogus: 1}`, true},
		{"a url pull with no url", `{to: "models"}`, true},
		{"a command pull with no guard", `{command: "true"}`, true},
		{"a malformed sha256", `{url: "https://example.com/x", sha256: "abc"}`, true},
		{"a non-bool extract", `{url: "https://example.com/x", extract: "yes"}`, true},
		{"a field the url arm does not carry", `{url: "https://example.com/x", lease: "sole"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDef(t, schema, "#Pull", tc.val)
			if tc.reject && err == nil {
				t.Fatalf("%s: accepted, want a refusal", tc.val)
			}
			if !tc.reject && err != nil {
				t.Fatalf("%s: refused with %v, want acceptance", tc.val, err)
			}
		})
	}
}

// TestVolumeFieldsShape exercises the `volume` node's field set (D-VOL-5/D-VOL-7, #VolumeFields):
// the backing defaults to an engine volume, `bind`/`encrypted` are the other backings, `from:`
// and `pull:` are optional, and an unknown backing or lease is refused.
func TestVolumeFieldsShape(t *testing.T) {
	schema := loadVmSchema(t)
	for _, tc := range []struct {
		name   string
		val    string
		reject bool
	}{
		{"empty starts an engine-backed volume", `{}`, false},
		{"bind backing with a host", `{type: "bind", host: "/home/u/data"}`, false},
		{"encrypted backing", `{type: "encrypted", lease: "exclusive"}`, false},
		{"an external volume is mounted, never created", `{external: true, pull: [{url: "https://example.com/x"}]}`, false},
		{"from a source", `{from: "a-source"}`, false},
		{"an unknown backing", `{type: "bogus"}`, true},
		{"an unknown lease", `{lease: "sole"}`, true},
		{"a from that is not a ref", `{from: "Not A Ref"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDef(t, schema, "#VolumeFields", tc.val)
			if tc.reject && err == nil {
				t.Fatalf("%s: accepted, want a refusal", tc.val)
			}
			if !tc.reject && err != nil {
				t.Fatalf("%s: refused with %v, want acceptance", tc.val, err)
			}
		})
	}
}

// TestDeployMountShape pins the deployment's `mount:` map (D-VOL-2): a deploy carries mount points
// by name, each a #Mount. A mount with an unknown field is refused, and so is a key that is not a
// #Name.
func TestDeployMountShape(t *testing.T) {
	schema := loadVmSchema(t)
	accept := []string{
		`{description: "a deploy", mount: {data: {path: "/data"}}}`,
		`{description: "a deploy", mount: {data: {path: "/data", name: "models"}}}`,
		`{description: "a deploy", mount: {data: {path: "/data", type: "bind", host: "/home/u/data"}}}`,
	}
	for _, val := range accept {
		if err := validateDef(t, schema, "#Deploy", val); err != nil {
			t.Fatalf("%s: refused with %v, want acceptance", val, err)
		}
	}
	reject := []string{
		`{description: "a deploy", mount: {data: {bogus: 1}}}`,
		`{description: "a deploy", mount: {"NotAName": {path: "/data"}}}`,
		`{description: "a deploy", mount: {data: {path: "relative"}}}`,
	}
	for _, val := range reject {
		if err := validateDef(t, schema, "#Deploy", val); err == nil {
			t.Fatalf("%s: accepted, want a refusal", val)
		}
	}
}

// TestMountPointCarriesPull pins D-PULL-1's landing on the candy side: a mount point carries a
// `pull:` list, which the mount-point cutover could not express before #Pull existed.
func TestMountPointCarriesPull(t *testing.T) {
	schema := loadVmSchema(t)
	if err := validateDef(t, schema, "#MountPoint", `{path: "/data", pull: [{url: "https://example.com/x"}]}`); err != nil {
		t.Fatalf("a mount point with a pull list is refused: %v", err)
	}
	if err := validateDef(t, schema, "#MountPoint", `{path: "/data", pull: [{bogus: 1}]}`); err == nil {
		t.Fatal("a mount point accepted a pull with no arm — #Pull is not enforced")
	}
}
