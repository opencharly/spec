package main

import (
	"os"
	"testing"
)

// D-PROTO-1: the committed proto is the rendered table. This fails when the committed
// proto/plugin.proto and a fresh render differ, so the wire cannot drift from #MethodTable.
func TestCommittedProtoIsTheRenderedTable(t *testing.T) {
	model, err := loadModel("../../protocol/schema")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := validateModel(&model); err != nil {
		t.Fatalf("validate: %v", err)
	}
	committed, err := os.ReadFile("../../proto/plugin.proto")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(renderProto(&model)) != string(committed) {
		t.Fatal("proto/plugin.proto is not the render of protocol/schema: regenerate it in the owning change: go run ./internal/wiregen -schema=protocol/schema -out=proto/plugin.proto, then protoc")
	}
	charly := false
	for _, s := range model.Services {
		if s.Name != "Charly" {
			continue
		}
		charly = true
		if len(s.Methods) != 29 {
			t.Fatalf("service Charly has %d methods, want 27 rows + describe + shutdown", len(s.Methods))
		}
	}
	if !charly {
		t.Fatal("service Charly is not rendered")
	}
}
