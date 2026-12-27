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

// DESIGN §4's method table, word for word: one row per method, plus the two control methods
// (D-PROTO-1). A change to the table must change this list, and the service is rendered from
// the table, so this is the gate that keeps the wire and the design one shape.
func TestMethodTableIsDesigns(t *testing.T) {
	ctx := cuecontext.New()
	v := loadCUE(t, ctx, "../../protocol/schema")
	rows := loadCUE(t, ctx, "../../schema").LookupPath(cue.ParsePath("method"))
	words := []string{}
	for it, _ := rows.Fields(); it.Next(); {
		words = append(words, it.Selector().Unquoted())
	}
	slices.Sort(words)
	want := []string{"activate", "admit", "audit", "bind", "build", "call", "capture", "check",
		"closure", "commit", "console", "copy", "delete", "enumerate", "erase", "exec", "forward", "get", "grant", "lease", "list", "log", "migrate", "project", "put", "read", "realize", "report",
		"resolve", "restore", "run", "status", "step", "transition", "unbind", "validate", "venue", "write"}
	if !slices.Equal(words, want) {
		t.Fatalf("method table rows = %v, want DESIGN §4's %v", words, want)
	}
	for word, role := range map[string]string{"check": "verb", "exec": "host", "bind": "type", "run": "subcommand", "call": "api", "build": "kind", "realize": "driver", "read": "driver", "write": "driver", "enumerate": "driver", "erase": "driver", "list": "host", "delete": "host"} {
		if got := rows.LookupPath(cue.ParsePath(word + ".role")); got.Err() != nil || gotKind(got) != role {
			t.Errorf("%s role = %v, want %q", word, got, role)
		}
	}
	streams := v.LookupPath(cue.ParsePath("#StreamMethodWord"))
	var got []string
	_ = streams.Decode(&got)
	slices.Sort(got)
	if wantStream := []string{"capture", "console", "copy", "exec", "log", "realize", "restore", "run"}; !slices.Equal(got, wantStream) {
		t.Errorf("streaming methods = %v, want %v", got, wantStream)
	}
}

func gotKind(v cue.Value) string { s, _ := v.String(); return s }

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
