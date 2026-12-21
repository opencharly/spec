package main

import (
	"path/filepath"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
)

const (
	describeDigests = `source_digest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ` +
		`schema_digest: "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ` +
		`manifest_digest: "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"`
	describeModule = `module: "github.com/opencharly/plugin-example", `
)

// D-PROTO-5, §4.4: the `describe` method answers the one DescribeOutput message, which carries
// #DescribeOutput as JSON, and the contract declares no other message that describes a plugin.
func TestDescribeAnswersTheDescribeOutputMessage(t *testing.T) {
	model, err := loadModel("../../protocol/schema")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var reply string
	for _, s := range model.Services {
		for _, m := range s.Methods {
			if m.Name == "describe" {
				reply = m.Response
			}
		}
	}
	if reply != "DescribeOutput" {
		t.Fatalf("describe answers %q, want DescribeOutput", reply)
	}
	for _, m := range model.Messages {
		switch m.Name {
		case "Capabilities", "PluginRequirement", "ProvidedCapability", "CLISubcommand", "DeployTraits", "StepContract":
			t.Errorf("the contract declares a %s message, but the describe reply is the one DescribeOutput message", m.Name)
		case "DescribeOutput":
			if len(m.Fields) != 2 || m.Fields[0].Name != "describe" || m.Fields[0].Type != "bytes" || m.Fields[1].Name != "error_json" {
				t.Errorf("DescribeOutput fields = %+v, want describe and error_json, both bytes", m.Fields)
			}
		}
	}
}

// D-PROTO-5: the methods `describe` lists for a key are methods of that key's role in the method
// table. The shape is schema's #DescribeOutput, tightened per role by the table.
func TestDescribeListsOnlyMethodsOfTheKeysRole(t *testing.T) {
	path, err := filepath.Abs("../../protocol/schema")
	if err != nil {
		t.Fatal(err)
	}
	ctx := cuecontext.New()
	v := ctx.BuildInstance(load.Instances([]string{"."}, &load.Config{Dir: path})[0])
	if err := v.Validate(); err != nil {
		t.Fatal(err)
	}
	shape := v.LookupPath(cue.ParsePath("#DescribeReplyShape"))
	if !shape.Exists() {
		t.Fatal("the protocol declares no #DescribeReplyShape")
	}
	accept := func(method string) error {
		body := "{" + describeModule + describeDigests + ", method: " + method + "}"
		return shape.Unify(ctx.CompileString(body)).Validate(cue.Concrete(true))
	}
	for name, method := range map[string]string{
		"a kind key with its role's methods":  `{kind: {example: ["validate", "resolve", "migrate", "build"]}}`,
		"a driver key with its role's method": `{driver: {pod: ["realize", "transition", "status", "venue"]}}`,
		"a verb key with check":               `{verb: {probe: ["check"]}}`,
		"a subcommand key with run":           `{subcommand: {check: ["run"]}}`,
	} {
		if err := accept(method); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	for name, method := range map[string]string{
		"a kind key listing a driver method":      `{kind: {example: ["realize"]}}`,
		"a verb key listing a kind method":        `{verb: {probe: ["validate"]}}`,
		"a subcommand key listing a host method":  `{subcommand: {check: ["get"]}}`,
		"a driver key listing a word of no table": `{driver: {pod: ["frobnicate"]}}`,
	} {
		if err := accept(method); err == nil {
			t.Errorf("%s was accepted: %s", name, method)
		}
	}
}
