package schema_test

import (
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// boxInit compiles the shipped schema and validates a #Box carrying the given init
// value, returning whether it satisfies the schema.
func boxInit(t *testing.T, init string) error {
	t.Helper()
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	box := v.LookupPath(cue.ParsePath("#Box"))
	if !box.Exists() {
		t.Fatal("#Box is not defined in the shipped schema")
	}
	unified := box.Unify(ctx.CompileString(`{init: "` + init + `"}`))
	if unified.Err() != nil {
		return unified.Err()
	}
	return unified.Validate(cue.Concrete(false))
}

// #Box.init has to accept exactly the init systems the build vocabulary defines: a
// word the vocabulary implements but this enum omits is unselectable.
func TestBoxInitAcceptsEveryVocabularyInit(t *testing.T) {
	for _, init := range []string{"supervisord", "systemd", "systemd-container"} {
		if err := boxInit(t, init); err != nil {
			t.Errorf("#Box.init rejects %q, which the build vocabulary defines as a "+
				"first-class init: a box cannot select an init charly implements\n%v", init, err)
		}
	}
}

// The enum must stay an enum. Widening it by loosening the type to `string` would make
// the case above pass while silently accepting typos, so the discrimination is asserted
// directly rather than assumed. `openrc` is asserted rejected because no init in the
// build vocabulary is named that.
func TestBoxInitStillRejectsAnUnknownInit(t *testing.T) {
	for _, bogus := range []string{"sysvinit", "runit", "Systemd", "", "openrc"} {
		if err := boxInit(t, bogus); err == nil {
			t.Errorf("#Box.init accepts %q, which no init in the build vocabulary defines — "+
				"the field has stopped constraining anything", bogus)
		}
	}
}

// The doc comment states the invariant the enum has to hold. Keep it: it is the reason
// the next init added to the vocabulary has to be added here too, and it is the only
// place that says so — spec cannot read charly's vocabulary to check it mechanically.
func TestBoxInitDocumentsItsInvariant(t *testing.T) {
	b, err := schema.FS.ReadFile("box.cue")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "the build vocabulary actually defines") {
		t.Error("box.cue no longer states why this enum's membership is constrained; " +
			"without it the next init can be omitted from this enum silently")
	}
}

// unifyDefMode validates a concrete value against a named definition in the shipped schema and
// returns the verdict. THE ONE implementation — the wrappers below differ only in the option they
// pass, because the mode IS the test's meaning.
//
// How strictly INCOMPLETENESS is judged is the point of the modes, on the pinned cue (v0.18.0):
//
//   - cue.Concrete(false) — STRUCTURAL (unifyDef): the corpus check. It ACCEPTS an incomplete value,
//     so it proves a shape is authorable without asserting that anything is required.
//   - cue.Final() — FINAL (unifyDefFinal): also surfaces list-arity violations and a missing field
//     inside a NESTED literal ("field is required but not present").
//   - cue.Concrete(true) — COMPLETE (call this directly): the only mode that reports a missing field
//     at the TOP LEVEL of the unified struct, which Final() accepts as an "incomplete value".
func unifyDefMode(t *testing.T, def, value string, mode ...cue.Option) error {
	t.Helper()
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	d := v.LookupPath(cue.ParsePath(def))
	if !d.Exists() {
		t.Fatalf("%s is not defined in the shipped schema", def)
	}
	u := d.Unify(ctx.CompileString(value))
	if u.Err() != nil {
		return u.Err()
	}
	return u.Validate(mode...)
}

// unifyDef validates a concrete value STRUCTURALLY: it proves a shape is authorable, never that a
// field is required.
func unifyDef(t *testing.T, def, value string) error {
	t.Helper()
	return unifyDefMode(t, def, value, cue.Concrete(false))
}

// unifyDefFinal is the FINAL mode — the teeth: it surfaces list-arity violations and a missing field
// inside a NESTED literal. It does NOT report a missing field at the TOP LEVEL of the unified struct;
// that shape reads as an "incomplete value" which Final() accepts and only cue.Concrete(true)
// reports, so a top-level-requiredness case calls unifyDefMode with cue.Concrete(true).
func unifyDefFinal(t *testing.T, def, value string) error {
	t.Helper()
	return unifyDefMode(t, def, value, cue.Final())
}

// TestCandyServicesAreDesigns pins a candy's `service:` to DESIGN.cue's #Service: one init-neutral
// entry per service, keyed by its name.
// TestCandyOsOverrideCarriesServices pins the per-`os` form of a candy service: the candy's own
// `service:` map stays, and one `os` may replace it under `os_override:`.
func TestCandyOsOverrideCarriesServices(t *testing.T) {
	ok := `{description: "d", service: {sshd: {exec: "/usr/bin/sshd -D"}}, os_override: {arch: {service: {sshd: {exec: "/usr/sbin/sshd -D"}}}, debian: {service: {sshd: {exec: "/usr/sbin/sshd -D -e"}}}}}`
	if err := unifyDef(t, "#Candy", ok); err != nil {
		t.Fatalf("#Candy refuses a per-os service override:\n%v", err)
	}
	for name, val := range map[string]string{
		"a field #OsOverride does not carry": `{description: "d", os_override: {arch: {mount: {}}}}`,
		"a service shape DESIGN refuses":     `{description: "d", os_override: {arch: {service: {sshd: {use_packaged: "sshd.service"}}}}}`,
	} {
		if err := unifyDefFinal(t, "#Candy", val); err == nil {
			t.Errorf("#Candy accepts %s", name)
		}
	}
}

func TestCandyServicesAreDesigns(t *testing.T) {
	ok := `{exec: "~/bin/svc", user: "app", restart: "on_failure", after: ["db"], env: {DATA: "$HOME/d"}, working_dir: "/srv", scope: "user", stop_timeout: "30s"}`
	if err := unifyDef(t, "#Service", ok); err != nil {
		t.Fatalf("#Service refuses DESIGN's service:\n%v", err)
	}
	if err := unifyDef(t, "#Candy", `{description: "d", service: {sshd: {exec: "/usr/bin/sshd -D"}}}`); err != nil {
		t.Fatalf("#Candy refuses a service keyed by name:\n%v", err)
	}
	for name, val := range map[string]string{
		"a list of services":        `{description: "d", service: [{name: "x", exec: "/bin/x"}]}`,
		"a packaged unit":           `{description: "d", service: {sshd: {use_packaged: "sshd.service"}}}`,
		"an enable flag":            `{description: "d", service: {sshd: {exec: "/bin/x", enable: true}}}`,
		"a distro filter":           `{description: "d", service: {sshd: {exec: "/bin/x", distro: ["arch"]}}}`,
		"a start delay":             `{description: "d", service: {sshd: {exec: "/bin/x", start_sec: 5}}}`,
		"a readiness poll":          `{description: "d", service: {sshd: {exec: "/bin/x", wait_for: {paths: ["/a"]}}}}`,
		"a restart word of systemd": `{description: "d", service: {sshd: {exec: "/bin/x", restart: "on-failure"}}}`,
		"an init specifier":         `{description: "d", service: {sshd: {exec: "%(ENV_HOME)s/bin/x"}}}`,
	} {
		if err := unifyDefFinal(t, "#Candy", val); err == nil {
			t.Errorf("#Candy accepts %s", name)
		}
	}
}
