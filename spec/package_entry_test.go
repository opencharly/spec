package spec

import (
	"encoding/json"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestCandyPackageEntryRoundTrip(t *testing.T) {
	const document = `{"description":"fixture","package":["ripgrep",{"name":"pip:demo","config":{"enabled":true,"nested":[1,"two"]}},{"name":"npm:other","config":{}},{"name":"cargo:absent"}],"os_override":{"arch":{"package":["pacman",{"name":"aur:demo","config":{"provider":"fixture"}}]}}}`
	for _, tc := range []struct {
		name   string
		decode func([]byte, any) error
		encode func(any) ([]byte, error)
	}{
		{"JSON", json.Unmarshal, json.Marshal},
		{"YAML", yaml.Unmarshal, yaml.Marshal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var candy Candy
			if err := tc.decode([]byte(document), &candy); err != nil {
				t.Fatal(err)
			}
			if len(candy.Package) != 4 || candy.Package[0].Name() != "ripgrep" || candy.Package[0].Managed() != nil {
				t.Fatalf("bare name not retained: %#v", candy.Package)
			}
			for _, i := range []int{1, 2} {
				if p := candy.Package[i].Managed(); p == nil || p.Config == nil {
					t.Fatalf("config presence lost on entry %d: %#v", i, p)
				}
			}
			if p := candy.Package[3].Managed(); p == nil || p.Config != nil {
				t.Fatalf("absent config not retained: %#v", p)
			}
			if got := candy.OSOverride["arch"].Package; len(got) != 2 || got[1].Name() != "aur:demo" {
				t.Fatalf("override lost entries: %#v", got)
			}
			data, err := tc.encode(candy)
			if err != nil {
				t.Fatal(err)
			}
			var want, got map[string]any
			if err := tc.decode([]byte(document), &want); err != nil {
				t.Fatal(err)
			}
			if err := tc.decode(data, &got); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"package", "os_override"} {
				if !reflect.DeepEqual(got[key], want[key]) {
					t.Errorf("%s changed on round trip:\n got %#v\nwant %#v", key, got[key], want[key])
				}
			}
		})
	}
}

func TestPackageEntryRejectsOtherShapes(t *testing.T) {
	for _, raw := range []string{`null`, `123`, `[]`, `{}`, `""`, `{"name":"ripgrep","description":"old"}`, `{"name":true}`} {
		t.Run(raw, func(t *testing.T) {
			for _, decode := range []func([]byte, any) error{json.Unmarshal, yaml.Unmarshal} {
				var p PackageEntry
				// yaml.v4 treats top-level null as an absent Go value before
				// invoking a custom decoder. The CUE package admission owns it.
				if err := decode([]byte(raw), &p); err == nil && (raw != "null" || p.Name() != "") {
					t.Fatalf("unexpected decoded entry %#v", p)
				}
			}
		})
	}
}
