package exec

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/opencharly/spec/climodel"
	"github.com/opencharly/spec/internal/boundtest"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// shellHost answers `exec` with the shell of this machine, which reads the input of the call as it arrives.
type shellHost struct{ pb.UnimplementedCharlyServer }

func (shellHost) Exec(stream pb.Charly_ExecServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	var in spec.ExecInput
	if err := json.Unmarshal(first.GetInputJson(), &in); err != nil {
		return err
	}
	cmd := exec.CommandContext(stream.Context(), string(in.Command[0]), string(in.Command[1]), string(in.Command[2]))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		defer func() { _ = stdin.Close() }()
		for {
			frame, err := stream.Recv()
			if err != nil {
				return // the end of the input, or of the call, which ends the command
			}
			var m spec.StreamWire
			if climodel.DecodeReceivedJSON("#Stream", frame.GetStreamJson(), &m) != nil || m.Chunk == nil {
				return
			}
			var data []byte
			if json.Unmarshal([]byte(`"`+string(m.Chunk.Data)+`"`), &data) != nil {
				return
			}
			if _, err := stdin.Write(data); err != nil {
				return
			}
		}
	}()
	_ = cmd.Wait() // its status is the answer
	if err := stream.Send(arm("stdout", out.String())); err != nil {
		return err
	}
	return stream.Send(exitFrame(cmd.ProcessState.ExitCode()))
}

// shellExecutor is an executor whose host is a shellHost at the other end of a socket.
func shellExecutor(t *testing.T) *Executor {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "s")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pb.RegisterCharlyServer(server, shellHost{})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("unix:"+socket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return NewInProcExecutor(pb.NewCharlyClient(conn), "web")
}

// within ends a call that would wait forever when the test's own limit is near.
func within(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	limit := boundtest.Limit(t)
	go func() {
		select {
		case <-limit:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx
}

// TestACommandReadsItsInputToTheEnd: `sha256sum` answers only after the end of its input, here one that is longer than
// an argument may be.
func TestACommandReadsItsInputToTheEnd(t *testing.T) {
	for name, input := range map[string]string{"nothing": "", "a line": "a key\n", "200 KiB": strings.Repeat("0123456789abcdef", 200*64)} {
		stdout, _, exit, err := shellExecutor(t).RunCaptureInput(within(t), "sha256sum; exit 3", "", strings.NewReader(input))
		if want := fmt.Sprintf("%x  -\n", sha256.Sum256([]byte(input))); err != nil || exit != 3 || stdout != want {
			t.Errorf("%s: stdout %q, exit %d, error %v; want %q and 3", name, stdout, exit, err, want)
		}
	}
}

// TestAnInputThatCannotBeReadEndsTheCommand: a command must not take the part it got for the whole.
func TestAnInputThatCannotBeReadEndsTheCommand(t *testing.T) {
	broken := errors.New("the disk is gone")
	input := io.MultiReader(strings.NewReader("half of a "), iotest.ErrReader(broken))
	stdout, _, _, err := shellExecutor(t).RunCaptureInput(within(t), "cat", "", input)
	if !errors.Is(err, broken) || stdout != "" {
		t.Fatalf("stdout %q, error %v; want the error of the input", stdout, err)
	}
}
