package spec

// need_convert_test.go — the authored side of the need projection: a candy's #CandyNeed
// converts to the #Need a resolved envelope carries (D-CAP-6), including the one shape the
// two spell differently (`parameter`, D-SCH-7).

import (
	"reflect"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestCandyNeedAsNeedProjectsEveryCapability(t *testing.T) {
	authored := `
gpu:
  amd:
    memory: 8G
    exclusive: true
device:
  kvm: {}
env:
  FOO: {}
secret:
  API: {}
endpoint:
  web:
    protocol: http
parameter:
  flavor:
    description: pick one
    one_of: [a, b]
`
	var candyNeed CandyNeed
	if err := yaml.Unmarshal([]byte(authored), &candyNeed); err != nil {
		t.Fatalf("decode an authored candy need: %v", err)
	}
	need := candyNeed.AsNeed()

	if got := need.Gpu["amd"].Memory; got != "8G" {
		t.Errorf("gpu[amd].memory = %q, want 8G", got)
	}
	if !need.Gpu["amd"].Exclusive {
		t.Error("gpu[amd].exclusive = false, want true")
	}
	if _, ok := need.Device["kvm"]; !ok {
		t.Error("device[kvm] is missing")
	}
	if _, ok := need.Env["FOO"]; !ok {
		t.Error("env[FOO] is missing")
	}
	if _, ok := need.Secret["API"]; !ok {
		t.Error("secret[API] is missing")
	}
	if got := need.Endpoint["web"].Protocol; got != "http" {
		t.Errorf("endpoint[web].protocol = %q, want http", got)
	}
	param, ok := need.Parameter["flavor"]
	if !ok {
		t.Fatal("parameter[flavor] is missing")
	}
	if param.Description != "pick one" {
		t.Errorf("parameter[flavor].description = %q, want \"pick one\"", param.Description)
	}
	if !reflect.DeepEqual(param.One_of, TextSet{"a", "b"}) {
		t.Errorf("parameter[flavor].one_of = %v, want [a b]", param.One_of)
	}
}

// TestCandyNeedAsNeedIsTheAuthoredCandyPath proves the projection from the shape the loader
// actually parses (a candy manifest's `need:`), not only from a hand-built struct.
func TestCandyNeedAsNeedIsTheAuthoredCandyPath(t *testing.T) {
	var candy Candy
	if err := yaml.Unmarshal([]byte("name: gpu-user\nneed:\n  gpu: {}\n  device:\n    kvm: {}\n"), &candy); err != nil {
		t.Fatalf("decode an authored candy: %v", err)
	}
	if candy.Need == nil {
		t.Fatal("the authored candy carried no need")
	}
	need := candy.Need.AsNeed()
	if _, ok := need.Gpu[""]; ok {
		t.Error("gpu: {} should be an EMPTY map (any vendor, D-HW-9), not a vendorless entry")
	}
	if need.Gpu == nil {
		t.Error("gpu: {} should decode to a non-nil empty map so a gpu need is distinguishable from none")
	}
	if _, ok := need.Device["kvm"]; !ok {
		t.Error("device[kvm] is missing")
	}
}

func TestNilCandyNeedAsNeedIsZero(t *testing.T) {
	var candyNeed *CandyNeed
	if got := candyNeed.AsNeed(); !reflect.DeepEqual(got, Need{}) {
		t.Errorf("nil CandyNeed.AsNeed() = %+v, want the zero Need", got)
	}
}
