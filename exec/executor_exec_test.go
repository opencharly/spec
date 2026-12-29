package exec

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/internal/boundtest"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// execStream is the client half of an `exec` call: it records what the executor sends and replays
// the frames the venue would stream (D-PROTO-10).
type execStream struct {
	grpc.ClientStream
	venue     []*pb.TerminalFrame
	sent      *[]*pb.TerminalFrame
	stdinSeen chan struct{}
	limit     <-chan time.Time
	closed    chan struct{} // when non-nil, Recv waits until the executor ends its side of the stream
}

func (s *execStream) Send(f *pb.TerminalFrame) error {
	*s.sent = append(*s.sent, f)
	if s.stdinSeen != nil && len(*s.sent) > 1 {
		select {
		case s.stdinSeen <- struct{}{}:
		default:
		}
	}
	return nil
}
func (s *execStream) Recv() (*pb.TerminalFrame, error) {
	if s.closed != nil {
		select {
		case <-s.closed:
		case <-time.After(10 * time.Second):
			return nil, errors.New("the executor never ended its side of the stream")
		}
		s.closed = nil
	}
	if s.stdinSeen != nil {
		select {
		case <-s.stdinSeen:
		case <-s.limit:
			return nil, errors.New("the executor never sent stdin")
		}
		s.stdinSeen = nil
	}
	if len(s.venue) == 0 {
		return nil, io.EOF
	}
	f := s.venue[0]
	s.venue = s.venue[1:]
	return f, nil
}
func (s *execStream) CloseSend() error {
	if s.closed != nil {
		select {
		case <-s.closed:
		default:
			close(s.closed)
		}
	}
	return nil
}

// venueClient is a CharlyClient whose `exec` row is a scripted venue.
type venueClient struct {
	pb.CharlyClient
	venue     []*pb.TerminalFrame
	sent      []*pb.TerminalFrame
	stdinSeen chan struct{}
	limit     <-chan time.Time // for stdinSeen
	waitClose bool             // the venue answers only after the executor ended its side of the stream
	call      context.Context  // of the last Exec
}

func (c *venueClient) Exec(ctx context.Context, _ ...grpc.CallOption) (pb.Charly_ExecClient, error) {
	c.call = ctx
	s := &execStream{venue: c.venue, sent: &c.sent, stdinSeen: c.stdinSeen, limit: c.limit}
	if c.waitClose {
		s.closed = make(chan struct{})
	}
	return s, nil
}

func arm(stream, data string) *pb.TerminalFrame {
	arm, _ := json.Marshal(map[string]any{"chunk": map[string]any{"stream": stream, "data": base64.StdEncoding.EncodeToString([]byte(data))}})
	return &pb.TerminalFrame{StreamJson: arm}
}

func exitFrame(code int) *pb.TerminalFrame {
	arm, _ := json.Marshal(map[string]any{"exit": map[string]any{"exit_status": code}})
	return &pb.TerminalFrame{StreamJson: arm}
}

// inputOf returns the row input the executor sent in its first frame.
func inputOf(t *testing.T, sent []*pb.TerminalFrame) map[string]any {
	t.Helper()
	if len(sent) == 0 {
		t.Fatal("the executor sent no frame")
	}
	var in map[string]any
	if err := json.Unmarshal(sent[0].GetInputJson(), &in); err != nil {
		t.Fatalf("first frame carries no row input: %v", err)
	}
	return in
}

func TestExecCaptureSplitsStreamsAndReturnsTheExit(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{arm("stdout", "out"), arm("stderr", "err"), exitFrame(3)}}
	stdout, stderr, exit, err := NewInProcExecutor(c, "web").RunCapture(context.Background(), "true")
	if err != nil {
		t.Fatalf("RunCapture: %v", err)
	}
	if stdout != "out" || stderr != "err" || exit != 3 {
		t.Fatalf("RunCapture = (%q, %q, %d), want (out, err, 3)", stdout, stderr, exit)
	}
	in := inputOf(t, c.sent)
	if cmd, _ := in["command"].([]any); len(cmd) != 3 || cmd[0] != "sh" || cmd[2] != "true" {
		t.Fatalf("command = %v, want sh -c true", in["command"])
	}
	if in["identity"] != "web" {
		t.Fatalf("identity = %v, want web", in["identity"])
	}
}

func TestRunSystemFailsOnANonZeroExitAndRunsAsRoot(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{exitFrame(2)}}
	if err := NewInProcExecutor(c, "web").RunSystem(context.Background(), "false", nil); err == nil {
		t.Fatal("RunSystem with exit 2 returned nil")
	}
	if got := inputOf(t, c.sent)["run_as"]; got != "root" {
		t.Fatalf("run_as = %v, want root", got)
	}
}

func TestRunUserRunsAsTheDeploymentUser(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{exitFrame(0)}}
	if err := NewInProcExecutor(c, "web").RunUser(context.Background(), "id", nil); err != nil {
		t.Fatalf("RunUser: %v", err)
	}
	if got := inputOf(t, c.sent)["run_as"]; got != nil && got != "" {
		t.Fatalf("run_as = %v, want empty (the deployment's user)", got)
	}
}

// TestRunRelaysTheStreams: the input, the output and the status of a command, as the user the caller names.
func TestRunRelaysTheStreams(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{arm("stdout", "out"), arm("stderr", "err"), exitFrame(7)}, stdinSeen: make(chan struct{}, 1), limit: boundtest.Limit(t)}
	var out, errOut strings.Builder
	exit, err := NewInProcExecutor(c, "web").Run(t.Context(), "sh", "postgres", spec.Stdio{In: strings.NewReader("typed"), Out: &out, Err: &errOut})
	if err != nil || exit != 7 || out.String() != "out" || errOut.String() != "err" {
		t.Errorf("exit %d, error %v, stdout %q, stderr %q", exit, err, out.String(), errOut.String())
	}
	if got := inputOf(t, c.sent)["run_as"]; got != "postgres" {
		t.Errorf("run_as = %v, want postgres", got)
	}
}

// TestRunEndsTheCommandThatNobodyReads: when its output cannot be written any more, the caller hears why, and the call
// ends, and the command with it.
func TestRunEndsTheCommandThatNobodyReads(t *testing.T) {
	for _, stream := range []string{"stdout", "stderr"} {
		c := &venueClient{venue: []*pb.TerminalFrame{arm(stream, "out"), exitFrame(0)}}
		reader, writer := io.Pipe()
		gone := errors.New("the reader is gone")
		_ = reader.CloseWithError(gone)
		if exit, err := NewInProcExecutor(c, "web").Run(t.Context(), "yes", "", spec.Stdio{Out: writer, Err: writer}); !errors.Is(err, gone) || exit != -1 {
			t.Errorf("%s: exit %d, error %v, want the one of the writer", stream, exit, err)
		}
		if c.call.Err() == nil {
			t.Errorf("%s: the command goes on after its output could not be written", stream)
		}
	}
}

// TestRunDropsOutputWithoutAWriter, and gives the status.
func TestRunDropsOutputWithoutAWriter(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{arm("stdout", "out"), arm("stderr", "err"), exitFrame(7)}}
	if exit, err := NewInProcExecutor(c, "web").Run(t.Context(), "sh", "", spec.Stdio{}); err != nil || exit != 7 {
		t.Errorf("exit %d, error %v", exit, err)
	}
}

func TestExecRejectsAStreamWithoutAnExit(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{arm("stdout", "out")}}
	if _, _, _, err := NewInProcExecutor(c, "web").RunCapture(context.Background(), "true"); err == nil {
		t.Fatal("a stream that ended without an exit status passed")
	}
}

// What is no #Stream message is `invalid` (D-PROTO-6): it ends the command, and does not pass for its output
// or its exit status.
func TestExecRefusesWhatIsNoStreamMessage(t *testing.T) {
	for what, message := range map[string]string{
		"an exit without a status": `{"exit":{}}`,
		"a chunk without data":     `{"chunk":{"stream":"stdout"}}`,
		"a stream of the agent":    `{"chunk":{"stream":"terminal","data":""}}`,
		"an unknown arm":           `{"signal":{}}`,
		"two arms":                 `{"exit":{"exit_status":0},"resize":{"height":1,"width":1}}`,
		"one arm twice":            `{"exit":{"exit_status":1},"exit":{"exit_status":0}}`,
		"two messages":             `{"exit":{"exit_status":0}}{"exit":{"exit_status":0}}`,
		"no arm":                   `{}`,
		"null":                     `null`,
		"nothing":                  ``,
	} {
		c := &venueClient{venue: []*pb.TerminalFrame{{StreamJson: []byte(message)}, exitFrame(0)}}
		_, _, _, err := NewInProcExecutor(c, "web").RunCapture(t.Context(), "true")
		if said, ok := errors.AsType[*callerror.Error](err); !ok || said.Said.Code != "invalid" {
			t.Errorf("%s: %v, want the error `invalid`", what, err)
		}
		if c.call.Err() == nil {
			t.Errorf("%s: the command goes on after its message was refused", what)
		}
	}
}

func TestExecRelaysStdinAsChunks(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{exitFrame(0)}, stdinSeen: make(chan struct{}, 1), limit: boundtest.Limit(t)}
	if _, err := NewInProcExecutor(c, "web").Run(t.Context(), "cat", "", spec.Stdio{In: strings.NewReader("hello")}); err != nil {
		t.Fatalf("exec: %v", err)
	}
	found := false
	for _, f := range c.sent[1:] {
		var a struct {
			Chunk *struct {
				Stream string
				Data   []byte
			} `json:"chunk"`
		}
		if json.Unmarshal(f.GetStreamJson(), &a) == nil && a.Chunk != nil && a.Chunk.Stream == "stdin" && string(a.Chunk.Data) == "hello" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no stdin chunk of %q in %d sent frames", "hello", len(c.sent))
	}
}

// stdinOf returns the content the executor sent as the command's input: the chunks of `stdin` after the first frame.
func stdinOf(t *testing.T, sent []*pb.TerminalFrame) []byte {
	t.Helper()
	chunks := make([][]byte, 0, max(len(sent)-1, 0))
	for _, f := range sent[1:] {
		var m spec.StreamWire
		if err := json.Unmarshal(f.GetStreamJson(), &m); err != nil || m.Chunk == nil || m.Chunk.Stream != "stdin" {
			t.Fatalf("a frame that is no chunk of stdin: %s", f.GetStreamJson())
		}
		data, err := base64.StdEncoding.DecodeString(string(m.Chunk.Data))
		if err != nil {
			t.Fatal(err)
		}
		chunks = append(chunks, data)
	}
	return bytes.Join(chunks, nil)
}

// TestPutFileShellQuotesThePath runs the generated script for real: a path naming `$`, a backtick,
// a space and a quote lands verbatim, because the path never reaches the shell unquoted (D-SCH-7).
func TestPutFileShellQuotesThePath(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"plain", "with space", "dollar$HOME", "back`tick", "quote'name"} {
		path := dir + "/" + name
		c := &venueClient{venue: []*pb.TerminalFrame{exitFrame(0)}, waitClose: true}
		if err := NewInProcExecutor(c, "web").PutFile(context.Background(), path, []byte("body"), 0o600, false); err != nil {
			t.Fatalf("PutFile: %v", err)
		}
		script, _ := inputOf(t, c.sent)["command"].([]any)
		if out, err := execScript(script[2].(string), stdinOf(t, c.sent)); err != nil {
			t.Fatalf("%s: the generated script failed: %v\n%s", name, err, out)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != "body" {
			t.Fatalf("%s: the file was not written where the path names it: %q %v", name, got, err)
		}
	}
}

// execScript runs a generated venue script with the local shell, with stdin as the command's input.
func execScript(script string, stdin []byte) (string, error) {
	cmd := exec.Command("sh", "-c", script)
	cmd.Stdin = bytes.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestPutFileAndGetFileUseTheVenue(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{exitFrame(0)}, waitClose: true}
	if err := NewInProcExecutor(c, "web").PutFile(context.Background(), "/etc/x", []byte("hi"), 0o600, true); err != nil {
		t.Fatalf("PutFile: %v", err)
	}
	in := inputOf(t, c.sent)
	if in["run_as"] != "root" {
		t.Fatalf("PutFile run_as = %v, want root", in["run_as"])
	}
	script, _ := in["command"].([]any)
	if len(script) != 3 || strings.Contains(script[2].(string), base64.StdEncoding.EncodeToString([]byte("hi"))) {
		t.Fatalf("PutFile script carries the content in the command line: %v", in["command"])
	}
	if got := string(stdinOf(t, c.sent)); got != "hi" {
		t.Fatalf("PutFile sent %q as the command's input, want hi", got)
	}
	c2 := &venueClient{venue: []*pb.TerminalFrame{arm("stdout", base64.StdEncoding.EncodeToString([]byte("file"))), exitFrame(0)}}
	got, err := NewInProcExecutor(c2, "web").GetFile(context.Background(), "/etc/x", false)
	if err != nil || string(got) != "file" {
		t.Fatalf("GetFile = (%q, %v), want file", got, err)
	}
	if errors.Is(err, io.EOF) {
		t.Fatal("unreachable")
	}
}

// TestAFailedCommandSaysWhy: every call that runs a command for its effect or its output fails with the exit status
// and what the command said, also a file that is not written.
func TestAFailedCommandSaysWhy(t *testing.T) {
	for name, call := range map[string]func(*Executor) error{
		"RunSystem": func(e *Executor) error { return e.RunSystem(t.Context(), "x", nil) },
		"RunUser":   func(e *Executor) error { return e.RunUser(t.Context(), "x", nil) },
		"PutFile":   func(e *Executor) error { return e.PutFile(t.Context(), "/etc/x", []byte("hi"), 0o600, true) },
		"GetFile":   func(e *Executor) error { _, err := e.GetFile(t.Context(), "/etc/x", true); return err },
		"VenueCapture": func(e *Executor) error {
			_, err := e.VenueCapture(t.Context(), "x")
			return err
		},
		"VenueRunSilent": func(e *Executor) error { return e.VenueRunSilent(t.Context(), "x") },
	} {
		for said, want := range map[string]string{"sh: Read-only file system\n": "command exited 1: sh: Read-only file system", "": "command exited 1"} {
			c := &venueClient{venue: []*pb.TerminalFrame{arm("stderr", said), exitFrame(1)}}
			if err := call(NewInProcExecutor(c, "web")); err == nil || err.Error() != want {
				t.Errorf("%s: %v, want %q", name, err, want)
			}
		}
	}
}
