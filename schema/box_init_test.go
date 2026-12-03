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
// directly rather than assumed. openrc is here because OpenRC was dropped with Alpine
// (opencharly/opencharly#1414): no distro or box uses it, so the word must not validate.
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
// How strictly INCOMPLETENESS is judged is the point of the modes, and it was measured on the pinned
// cue (v0.16.1):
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

// The portable lifecycle field must be authorable on a service. It is honoured by both
// inits — the admission rule that keeps a single-init knob out of the shared schema and
// in unit_options: instead.
func TestCandyServiceAcceptsPortableLifecycleFields(t *testing.T) {
	for _, tc := range []struct{ name, val string }{
		{"type", `{name: "x", exec: "/bin/x", type: "notify"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := unifyDef(t, "#CandyService", tc.val); err != nil {
				t.Errorf("#CandyService rejects %s:\n%v", tc.name, err)
			}
		})
	}
}

// requires, restart_sec and watchdog_sec were admitted only because OpenRC honoured them
// beside systemd; supervisord honours none. With OpenRC dropped (opencharly/opencharly#1414)
// each is a single-init knob, so the admission rule moves it into unit_options.systemd:
// the typed field must be REJECTED (#CandyService is closed) and the systemd directive
// must be authorable through the escape hatch.
func TestCandyServiceSingleInitLifecycleKnobsLiveInUnitOptions(t *testing.T) {
	for _, tc := range []struct{ name, val string }{
		{"requires", `{name: "x", exec: "/bin/x", requires: ["a.service"]}`},
		{"restart_sec", `{name: "x", exec: "/bin/x", restart_sec: "5s"}`},
		{"watchdog_sec", `{name: "x", exec: "/bin/x", watchdog_sec: "30s"}`},
	} {
		t.Run("reject typed "+tc.name, func(t *testing.T) {
			if err := unifyDef(t, "#CandyService", tc.val); err == nil {
				t.Errorf("#CandyService accepts the typed %s field, which only systemd honours", tc.name)
			}
		})
	}
	ok := `{name: "x", exec: "/bin/x", unit_options: {systemd: {Requires: ["a.service"], RestartSec: "5s", WatchdogSec: "30s"}}}`
	if err := unifyDef(t, "#CandyService", ok); err != nil {
		t.Errorf("#CandyService rejects the systemd lifecycle directives through unit_options:\n%v", err)
	}
}

// type: is an enum, not free text — a typo must not reach a template and render an
// invalid Type= directive.
func TestCandyServiceTypeIsConstrained(t *testing.T) {
	if err := unifyDef(t, "#CandyService", `{name: "x", exec: "/bin/x", type: "notifyy"}`); err == nil {
		t.Error("#CandyService accepts an unknown service type; the field constrains nothing")
	}
}

// unit_options is the one escape hatch for init-specific directives. It must take a
// scalar OR a list per directive — systemd repeats directives such as
// RuntimeDirectory= once per element — and it must be keyed by init name, so a
// template reads only its own.
func TestCandyServiceUnitOptionsTakeScalarsAndLists(t *testing.T) {
	val := `{
		name: "x", exec: "/bin/x",
		unit_options: {
			systemd: {
				KillMode: "process"
				RuntimeDirectory: ["cstream", "cstream/leaders"]
			}
			supervisord: {stopasgroup: "true"}
		}
	}`
	if err := unifyDef(t, "#CandyService", val); err != nil {
		t.Errorf("#CandyService rejects unit_options with a scalar and a list:\n%v", err)
	}
}

// The render context is what every init's template renders against, so the same
// fields have to reach it — a field on the entry that never lands in the context is
// unreachable from any template.
func TestServiceRenderContextCarriesTheSameFields(t *testing.T) {
	val := `{
		name: "x", exec: "/bin/x", type: "notify",
		unit_options: {systemd: {Slice: "session.slice"}}
	}`
	if err := unifyDef(t, "#ServiceRenderContext", val); err != nil {
		t.Errorf("#ServiceRenderContext cannot carry the portable fields:\n%v", err)
	}
}

// wait_for replaces nine hand-rolled poll loops in the candy corpus. paths is the
// whole surface: every one of those loops waits on a filesystem path.
func TestCandyServiceAcceptsWaitFor(t *testing.T) {
	ok := `{name: "x", exec: "/bin/x", wait_for: {paths: ["/run/a.sock"], timeout: "30s"}}`
	if err := unifyDef(t, "#CandyService", ok); err != nil {
		t.Errorf("#CandyService rejects wait_for:\n%v", err)
	}
	// A bare int timeout, matching stop_timeout's shape rather than a second convention.
	if err := unifyDef(t, "#CandyService", `{name: "x", exec: "/bin/x", wait_for: {paths: ["/a"], timeout: 30}}`); err != nil {
		t.Errorf("#CandyService rejects an integer wait_for timeout:\n%v", err)
	}
	// paths is REQUIRED: a wait_for waiting for nothing is a no-op that reads like a
	// guard. Required-field violations only surface under final validation, so this
	// case validates concretely rather than structurally.
	if err := unifyDefFinal(t, "#CandyService", `{name: "x", exec: "/bin/x", wait_for: {timeout: "30s"}}`); err == nil {
		t.Error("#CandyService accepts a wait_for with no paths — a guard that guards nothing")
	}
	if err := unifyDef(t, "#ServiceRenderContext", ok); err != nil {
		t.Errorf("#ServiceRenderContext cannot carry wait_for:\n%v", err)
	}
}
