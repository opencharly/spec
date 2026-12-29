package exec

import (
	"reflect"
	"strings"
	"testing"

	"github.com/opencharly/spec/climodel"
	"github.com/opencharly/spec/spec"
)

func venueFromWire(t *testing.T, wire string) spec.DeployExecutor {
	t.Helper()
	v, err := climodel.DecodeVenueOutputJSON([]byte(wire))
	if err != nil {
		t.Fatalf("DecodeVenueOutputJSON(%s): %v", wire, err)
	}
	ex, err := VenueFromOutput(v)
	if err != nil {
		t.Fatalf("VenueFromOutput(%s): %v", wire, err)
	}
	return ex
}

func TestVenueFromOutputShell(t *testing.T) {
	ex := venueFromWire(t, `{"shell":{},"access":["exec"]}`)
	sh, ok := ex.(ShellExecutor)
	if !ok || !sh.MachineVenue {
		t.Fatalf("want ShellExecutor{MachineVenue: true}, got %#v", ex)
	}
}

func TestVenueFromOutputRefusesMissingAccess(t *testing.T) {
	v, err := climodel.DecodeVenueOutputJSON([]byte(`{"shell":{},"access":["copy"]}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = VenueFromOutput(v)
	if err == nil || !strings.Contains(err.Error(), "venue shell does not serve exec") {
		t.Fatalf("want an error naming the venue and the lacking access, got %v", err)
	}
}

func TestVenueFromOutputSSH(t *testing.T) {
	ex := venueFromWire(t, `{"ssh":{"host":"fixture.invalid","port":2222,"user":"arch","option":{"StrictHostKeyChecking":"accept-new","ServerAliveInterval":"30"}},"access":["exec"]}`)
	ssh, ok := ex.(*SSHExecutor)
	if !ok {
		t.Fatalf("want *SSHExecutor, got %#v", ex)
	}
	if ssh.Host != "fixture.invalid" || ssh.Port != 2222 || ssh.User != "arch" {
		t.Fatalf("SSHExecutor fields: %#v", ssh)
	}
	wantArgs := []string{"-o", "ServerAliveInterval=30", "-o", "StrictHostKeyChecking=accept-new"}
	if !reflect.DeepEqual(ssh.Args, wantArgs) {
		t.Fatalf("Args = %v, want %v", ssh.Args, wantArgs)
	}
}

func TestVenueFromOutputSSHDefaultPort(t *testing.T) {
	ex := venueFromWire(t, `{"ssh":{"host":"fixture.invalid"},"access":["exec"]}`)
	ssh, ok := ex.(*SSHExecutor)
	if !ok {
		t.Fatalf("want *SSHExecutor, got %#v", ex)
	}
	if ssh.Port != 22 {
		t.Fatalf("Port = %d, want the arm default 22", ssh.Port)
	}
}

func TestVenueFromOutputContainer(t *testing.T) {
	anEngine(t, "podman", "")
	ex := venueFromWire(t, `{"container":{"driver":"podman","name":"web"},"access":["exec"]}`)
	ne, ok := ex.(*NestedExecutor)
	if !ok {
		t.Fatalf("want *NestedExecutor, got %#v", ex)
	}
	if ne.Jump.Kind != JumpContainerExec || ne.Jump.Engine != "podman" || ne.Jump.Target != "web" {
		t.Fatalf("jump = %#v", ne.Jump)
	}
	if _, ok := ne.Parent.(ShellExecutor); !ok {
		t.Fatalf("parent = %#v, want ShellExecutor", ne.Parent)
	}
}

func TestVenueFromOutputNestedContainerViaSSH(t *testing.T) {
	ex := venueFromWire(t, `{"container":{"driver":"podman","name":"guest"},"access":["exec"],"via":{"ssh":{"host":"fixture.invalid","port":2222,"user":"arch"},"access":["exec"]}}`)
	ne, ok := ex.(*NestedExecutor)
	if !ok {
		t.Fatalf("want *NestedExecutor, got %#v", ex)
	}
	if ne.Jump.Kind != JumpContainerExec || ne.Jump.Engine != "podman" || ne.Jump.Target != "guest" {
		t.Fatalf("jump = %#v", ne.Jump)
	}
	parent, ok := ne.Parent.(*SSHExecutor)
	if !ok {
		t.Fatalf("parent = %#v, want *SSHExecutor", ne.Parent)
	}
	if parent.Host != "fixture.invalid" || parent.Port != 2222 || parent.User != "arch" {
		t.Fatalf("parent = %#v", parent)
	}
}

func TestVenueFromOutputNestedSSHViaSSH(t *testing.T) {
	ex := venueFromWire(t, `{"ssh":{"host":"inner.invalid","port":2222,"user":"bob","option":{"ServerAliveInterval":"30"}},"access":["exec"],"via":{"ssh":{"host":"outer.invalid"},"access":["exec"]}}`)
	ne, ok := ex.(*NestedExecutor)
	if !ok {
		t.Fatalf("want *NestedExecutor, got %#v", ex)
	}
	if ne.Jump.Kind != JumpSSH || ne.Jump.Target != "bob@inner.invalid:2222" {
		t.Fatalf("jump = %#v", ne.Jump)
	}
	if !reflect.DeepEqual(ne.Jump.ExtraArgs, []string{"-o", "ServerAliveInterval=30"}) {
		t.Fatalf("jump ExtraArgs = %v", ne.Jump.ExtraArgs)
	}
	parent, ok := ne.Parent.(*SSHExecutor)
	if !ok || parent.Host != "outer.invalid" || parent.Port != 22 {
		t.Fatalf("parent = %#v", ne.Parent)
	}
}

func TestVenueFromOutputNestedMissingParentAccess(t *testing.T) {
	v, err := climodel.DecodeVenueOutputJSON([]byte(`{"container":{"driver":"podman","name":"guest"},"access":["exec"],"via":{"ssh":{"host":"fixture.invalid"},"access":["copy"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = VenueFromOutput(v)
	if err == nil || !strings.Contains(err.Error(), "venue ssh does not serve exec") {
		t.Fatalf("want an error naming the parent venue, got %v", err)
	}
}

func TestVenueFromOutputRefusesNonExecArm(t *testing.T) {
	v, err := climodel.DecodeVenueOutputJSON([]byte(`{"kvm":{"address":"fixture.invalid:5900"},"access":["exec"]}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = VenueFromOutput(v)
	if err == nil || !strings.Contains(err.Error(), "venue kvm") {
		t.Fatalf("want an error naming the kvm venue, got %v", err)
	}
}

func TestVenueFromOutputEmpty(t *testing.T) {
	if _, err := VenueFromOutput(nil); err == nil {
		t.Fatal("want an error for an empty venue output")
	}
}
