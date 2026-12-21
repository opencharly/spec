package main

import (
	"testing"
)

// D-PROTO-5: the `describe` method answers the one DescribeOutput message, which carries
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
