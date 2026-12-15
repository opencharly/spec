package climodel_test

import (
	"strings"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/encoding/yaml"

	"github.com/opencharly/spec/climodel"
)

func TestRepositoryDirectiveAdmission(t *testing.T) {
	const project = "room: {pod: {from: boxes.example, config: {driver: a-label}}}\n"
	for _, tc := range []struct {
		name, source, rejected string
	}{
		{name: "driver label inside opaque node", source: project},
		{name: "project defaults are not keeper directive", source: project + "default: {image_registry: ghcr.io/example}\n"},
		{name: "ordinary import", source: project + "import: {base: {path: ../base}}\n"},
		{name: "keeper selector", source: "driver: {pod: bubblewrap}\n", rejected: "driver"},
		{name: "explicit empty selector", source: "driver: {}\n", rejected: "driver"},
		{name: "null selector", source: "driver: null\n", rejected: "driver"},
		{name: "resource", source: "resource: {worker: {cpu: core}}\n", rejected: "resource"},
		{name: "local install even when false", source: "local_install: false\n", rejected: "local_install"},
		{name: "private section", source: "section: {}\n", rejected: "section"},
		{name: "explicit matching default port", source: "port_range: {from: 40000, to: 49999}\n", rejected: "port_range"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := yaml.Extract("charly.yml", []byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			raw := cuecontext.New().BuildFile(file)
			before, err := raw.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			err = climodel.ValidateRepositoryDirectives(raw)
			if tc.rejected == "" {
				if err != nil {
					t.Fatalf("repository refused: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.rejected) {
				t.Fatalf("expected refusal naming %q, got %v", tc.rejected, err)
			}
			after, err := raw.MarshalJSON()
			if err != nil || string(after) != string(before) {
				t.Fatalf("guard changed the authored document: %q, %v", after, err)
			}
		})
	}
}

func TestRepositoryDirectiveRejectsDocumentStream(t *testing.T) {
	file, err := yaml.Extract("charly.yml", []byte("example: {}\n---\ndriver: {pod: bubblewrap}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := climodel.ValidateRepositoryDirectives(cuecontext.New().BuildFile(file)); err == nil {
		t.Fatal("document stream accepted as a single authored mapping")
	}
}
