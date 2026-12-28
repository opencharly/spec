package schema_test

import (
	"sort"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/climodel"
)

// #NodeDefault (DESIGN D-DEF-2) is a partial of the fields a pod or vm writes: the §14.5 example's
// `default:` validates, the entry default (D-DEF-4) is an ordinary entry of the map's own type, no
// shape takes a `null` (D-DEF-5), and identity or authorization is never a field of it.
func TestNodeDefaultShape(t *testing.T) {
	v := compileShipped(t)
	ctx := cuecontext.New()
	check := func(lit string) error {
		u := v.LookupPath(cue.ParsePath("#NodeDefault")).Unify(ctx.CompileString(lit))
		if u.Err() != nil {
			return u.Err()
		}
		return u.Validate(cue.Concrete(true))
	}
	for _, ok := range []string{
		`publish: {page: {}}, mount: {default: {type: "bind"}}`, // DESIGN §14.5's example
		`mount: {site: {path: "/srv", name: "machine.site"}}`,   // D-VOL-2: an inner volume, by its dotted path
		`mount: {data: {host: "$CHARLY_DATA_HOME/web", writable: true}}`,
		`placement: {namespace: "web", pull_policy: "if_missing", node_selector: {zone: "a"}}`,
		`placement: {pull_policy: "always"}`,
		`placement: {pull_policy: "never"}`,
		`update_gate: "skip", concurrency: 2`,
		`use: {env: {LOG_LEVEL: {default: "info"}}}`, // the value form inside the node form
		``,
	} {
		if err := check(ok); err != nil {
			t.Errorf("#NodeDefault {%s} rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`disposable: true`, // D-DEF-2: never authorization (design/negative/default-disposable.yaml)
		`preemptible: true`,
		`ephemeral: {ttl: "1h"}`,
		`from: "web-box"`, // D-DEF-2: never identity
		`connect: "x"`,
		`mount: {data: {type: "tmpfs"}}`,           // not a volume backing word
		`mount: {data: {host: "relative/path"}}`,   // D-STORE-13: a literal or token-relative host path
		`placement: {pull_policy: "sometimes"}`,    // a closed pull policy
		`placement: {pull_policy: "IfNotPresent"}`, // D-NAME-3: the cluster's own name is a row's native, never a word
		`placement: {pull_policy: "Always"}`,
		`concurrency: 0`,               // a count is positive
		`mount: {cache: {name: null}}`, // D-DEF-5: core takes a null out before the schema sees the node
		`mount: {cache: null}`,
		`publish: null`,
		`mount: {cache: {name: "Not a ref"}}`, // D-VOL-2: a reference
		`mount: {"Not_A_Name": {path: "/x"}}`, // entry keys are #Name
	} {
		if check(bad) == nil {
			t.Errorf("#NodeDefault {%s} accepted", bad)
		}
	}
	// D-VOL-2: the name of a mount references a node of the kind `volume`, and core reads the kind here.
	name := v.LookupPath(cue.MakePath(cue.Def("#Mount"), cue.Str("name").Optional()))
	if got := name.Attribute("ref"); got.Contents() != "volume" {
		t.Errorf("#Mount.name references %q, want a volume", got.Contents())
	}
}

// A pull policy is a snake_case word whose `native` is the cluster's own name (D-NAME-2, D-NAME-3):
// #Placement accepts each word of _pullPolicy and refuses its native name, and climodel.Native reads
// the Kubernetes image pull policy a generator writes from the schema itself (D-GEN-5).
func TestPullPolicyNatives(t *testing.T) {
	want := map[string]string{"always": "Always", "if_missing": "IfNotPresent", "never": "Never"}
	words := make([]string, 0, len(want))
	for w, native := range want {
		got, err := climodel.Native("_pullPolicy", w)
		if err != nil || got != native {
			t.Errorf("climodel.Native(_pullPolicy, %q) = %q, %v; want %q", w, got, err, native)
		}
		words = append(words, w)
	}
	if _, err := climodel.Native("_pullPolicy", "IfNotPresent"); err == nil {
		t.Error("climodel.Native(_pullPolicy, IfNotPresent) found a row: a native name is not a word")
	}
	sort.Strings(words)
	placement := compileShipped(t).LookupPath(cue.ParsePath("#Placement"))
	ctx := cuecontext.New()
	for _, w := range words {
		u := placement.Unify(ctx.CompileString(`pull_policy: "` + w + `"`))
		if err := u.Validate(cue.Concrete(true)); err != nil {
			t.Errorf("#Placement rejects the word %q: %v", w, err)
		}
		native := want[w]
		if placement.Unify(ctx.CompileString(`pull_policy: "`+native+`"`)).Validate(cue.Concrete(true)) == nil {
			t.Errorf("#Placement accepts the native name %q as a word", native)
		}
	}
}

// The selection form of `default` (DESIGN §14.5, D-DRV-1): a subsystem's `default` names one of its
// own drivers. The former boolean `default: true` flag on a driver row (D-DEF-1 bans a boolean
// default flag) is no longer a field of #DriverRow.
func TestSubsystemDefaultSelection(t *testing.T) {
	v := compileShipped(t)
	ctx := cuecontext.New()
	want := map[string]string{"pod": "podman", "vm": "libvirt", "kubernetes": "kind", "agent": "pi", "secret": "secret_service"}
	for sub, drv := range want {
		got, err := v.LookupPath(cue.MakePath(cue.Hid("_subsystemDefault", "_"), cue.Str(sub))).String()
		if err != nil {
			t.Fatalf("_subsystemDefault.%s: %v", sub, err)
		}
		if got != drv {
			t.Errorf("_subsystemDefault.%s = %q, want %q", sub, got, drv)
		}
	}
	// A default naming another subsystem's driver fails the D-DRV-1 constraint.
	bad := v.FillPath(cue.MakePath(cue.Hid("_subsystem", "_"), cue.Str("pod"), cue.Str("default")), "libvirt")
	if bad.LookupPath(cue.MakePath(cue.Hid("_subsystemDefault", "_"), cue.Str("pod"))).Validate(cue.Concrete(true)) == nil {
		t.Error("_subsystem.pod.default: \"libvirt\" (a vm driver) accepted")
	}
	// The boolean flag is gone from the driver row.
	row := v.LookupPath(cue.ParsePath("#DriverRow")).Unify(ctx.CompileString(`subsystem: "pod", default: true`))
	if row.Validate() == nil {
		t.Error("#DriverRow still accepts a boolean `default` flag (D-DEF-1)")
	}
}
