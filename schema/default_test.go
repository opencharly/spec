package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
)

// #NodeDefault (DESIGN D-DEF-2) is a partial of the fields a pod or vm writes: the §14.5 example's
// `default:` validates, the entry default (D-DEF-4) is an ordinary entry of the map's own type, an
// explicit null clears an inherited mount name (D-DEF-5), and identity or authorization is never a
// field of it.
func TestNodeDefaultShape(t *testing.T) {
	v := compileShipped(t)
	ctx := v.Context()
	check := func(lit string) error {
		u := v.LookupPath(cue.ParsePath("#NodeDefault")).Unify(ctx.CompileString(lit))
		if u.Err() != nil {
			return u.Err()
		}
		return u.Validate(cue.Concrete(true))
	}
	for _, ok := range []string{
		`publish: {page: {}}, mount: {default: {type: "bind"}}`, // DESIGN §14.5's example
		`mount: {cache: {path: "/var/cache/web", name: null}}`,  // D-DEF-5: null clears an inherited name
		`mount: {data: {host: "$CHARLY_DATA_HOME/web", writable: true}}`,
		`placement: {namespace: "web", pull_policy: "IfNotPresent", node_selector: {zone: "a"}}`,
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
		`mount: {data: {type: "tmpfs"}}`,         // not a volume backing word
		`mount: {data: {host: "relative/path"}}`, // D-STORE-13: a literal or token-relative host path
		`placement: {pull_policy: "Sometimes"}`,  // a closed pull policy
		`concurrency: 0`,                         // a count is positive
		`mount: {"Not_A_Name": {path: "/x"}}`,    // entry keys are #Name
	} {
		if check(bad) == nil {
			t.Errorf("#NodeDefault {%s} accepted", bad)
		}
	}
}

// The selection form of `default` (DESIGN §14.5, D-DRV-1): a subsystem's `default` names one of its
// own drivers. The former boolean `default: true` flag on a driver row (D-DEF-1 bans a boolean
// default flag) is no longer a field of #DriverRow.
func TestSubsystemDefaultSelection(t *testing.T) {
	v := compileShipped(t)
	ctx := v.Context()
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
