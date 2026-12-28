package main

import (
	"path/filepath"
	"slices"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
	pb "github.com/opencharly/spec/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// S11: every row is data its row schema types, so a row with a role no table declares, a field the
// schema does not have, or no output is refused.
func TestMethodRowSchemaRefusesABadRow(t *testing.T) {
	ctx := cuecontext.New()
	v := loadCUE(t, ctx, "../../schema")
	row := v.LookupPath(cue.ParsePath("#MethodRow"))
	check := func(body string) error {
		return row.Unify(ctx.CompileString(body)).Validate(cue.Concrete(true))
	}
	if err := check(`{role: "verb", input: {}, output: {}}`); err != nil {
		t.Fatalf("a row of the table's form was refused: %v", err)
	}
	for name, body := range map[string]string{
		"a role of no table":       `{role: "nothing", input: {}, output: {}}`,
		"a field of no schema":     `{role: "verb", input: {}, output: {}, msg: "A"}`,
		"no input":                 `{role: "verb", output: {}}`,
		"no output":                `{role: "verb", input: {}}`,
		"a stream that is no bool": `{role: "verb", input: {}, output: {}, stream: "yes"}`,
	} {
		if err := check(body); err == nil {
			t.Errorf("%s was accepted: %s", name, body)
		}
	}
}

// loadCUE builds the CUE package in dir and fails the test on any error of the way there, so a
// package that does not load is never read as an empty one.
func loadCUE(t *testing.T, ctx *cue.Context, dir string) cue.Value {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	inst := load.Instances([]string{"."}, &load.Config{Dir: abs})[0]
	if inst.Err != nil {
		t.Fatalf("load %s: %v", dir, inst.Err)
	}
	v := ctx.BuildInstance(inst)
	if err := v.Validate(); err != nil {
		t.Fatalf("build %s: %v", dir, err)
	}
	return v
}

// TestTheDirectionOfEachStream holds the RPC of every row to DESIGN's table of the streaming methods (D-PROTO-10):
// the caller of `run`, `exec`, `copy` and `console` sends more than its input, and no other caller does.
func TestTheDirectionOfEachStream(t *testing.T) {
	table := loadCUE(t, cuecontext.New(), "../../schema").LookupPath(cue.ParsePath("method"))
	rpcs := pb.File_plugin_proto.Services().ByName("Charly").Methods()
	bothWays := []string{"run", "exec", "copy", "console"}
	for it, _ := table.Fields(); it.Next(); {
		word := it.Selector().Unquoted()
		rpc := rpcs.ByName(protoreflect.Name(word))
		if rpc == nil {
			t.Errorf("%s has no RPC", word)
			continue
		}
		streams, _ := it.Value().LookupPath(cue.ParsePath("stream")).Bool()
		if rpc.IsStreamingServer() != streams || rpc.IsStreamingClient() != slices.Contains(bothWays, word) {
			t.Errorf("%s: the caller streams %t and the plugin %t, want %t and %t", word,
				rpc.IsStreamingClient(), rpc.IsStreamingServer(), slices.Contains(bothWays, word), streams)
		}
	}
}
