// executor.go — the plugin-side handle to the host's rows of the one method-table service
// (D-PROTO-1, D-PROTO-13). An out-of-process plugin runs commands on the venue and reaches the
// stores by calling the host's `exec`, `forward`, `get`, `put`, `list` and `delete` rows; the plugin never holds the executor.
package exec

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/climodel"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"github.com/opencharly/spec/transport"
)

// Executor is the plugin-side handle to the host's rows over the reverse channel. identity is the
// deployment a command works on; it is empty for a check, whose commands and ports are those of the
// venue core resolved for that check (D-VENUE-5). Permission comes from the call (D-PROTO-12).
type Executor struct {
	client   pb.CharlyClient
	identity string
	// stdin, stdout and stderr are the terminal a `run`/`exec` relay reads and writes; a nil field is
	// this process's own, so an installed plugin uses its real terminal and a test its buffers.
	stdin          io.Reader
	stdout, stderr io.Writer
}

// terminal resolves the relay's endpoints, defaulting each to this process's own.
func (e *Executor) terminal() (io.Reader, io.Writer, io.Writer) {
	in, out, errw := e.stdin, e.stdout, e.stderr
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	if errw == nil {
		errw = os.Stderr
	}
	return in, out, errw
}

// ExecutorFromHost returns the plugin-side executor for identity over the process's one client of
// the host's Charly service, on the descriptor CHARLY_HOST_SOCKET numbers (D-PROTO-2). Every call
// shares that client, which ends with the plugin process.
func ExecutorFromHost(identity string) (*Executor, error) {
	client, err := transport.HostClient()
	if err != nil {
		return nil, err
	}
	return &Executor{client: client, identity: identity}, nil
}

// NewInProcExecutor wraps an in-proc pb.CharlyClient (no socket) as an *Executor — the
// in-process twin of the host-socket path, so a compiled-in plugin reaches the SAME rows.
func NewInProcExecutor(client pb.CharlyClient, identity string) *Executor {
	return &Executor{client: client, identity: identity}
}

// executorCtxKey keys the in-proc *Executor carried on the call context.
type executorCtxKey struct{}

// ContextWithExecutor returns ctx carrying an in-proc *Executor.
func ContextWithExecutor(ctx context.Context, e *Executor) context.Context {
	return context.WithValue(ctx, executorCtxKey{}, e)
}

// ExecutorFromContext returns the in-proc *Executor carried on ctx, if any.
func ExecutorFromContext(ctx context.Context) (*Executor, bool) {
	e, ok := ctx.Value(executorCtxKey{}).(*Executor)
	return e, ok && e != nil
}

// ExecutorForInvoke resolves the host executor for a plugin's call, transport-invisibly: an
// in-proc compiled-in plugin gets it from the context; an out-of-process plugin dials the
// descriptor CHARLY_HOST_SOCKET numbers.
func ExecutorForInvoke(ctx context.Context, identity string) (*Executor, error) {
	if e, ok := ExecutorFromContext(ctx); ok {
		return e, nil
	}
	return ExecutorFromHost(identity)
}

// Venue names the deployment this executor operates on.
func (e *Executor) Venue(context.Context) (string, error) { return e.identity, nil }

// exec runs script on the venue as runAs (empty: the deployment's user), relaying stdin and its end when
// non-nil and writing chunks to stdout/stderr. It returns the exit status. A stdin that cannot be read ends the
// command, which would take what it has for the whole input.
func (e *Executor) exec(ctx context.Context, script string, runAs spec.Account, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // a refused message ends the command too
	stream, err := e.client.Exec(ctx)
	if err := callerror.Received(err, nil); err != nil {
		return -1, err
	}
	input, err := json.Marshal(spec.ExecInput{
		Identity: spec.Ref(e.identity),
		Command:  []spec.Text{"sh", "-c", spec.Text(script)},
		Run_as:   runAs,
	})
	if err != nil {
		return -1, err
	}
	first := &pb.TerminalFrame{InputJson: input}
	if h, ok := CallHeaderFromContext(ctx); ok {
		first.HeaderJson = h.json()
		first.CallId = h.CallID
	}
	if stdin != nil { // an empty chunk says that an input follows; without it the command has none
		m, err := json.Marshal(spec.StreamWire{Chunk: &spec.StreamChunk{Stream: "stdin"}})
		if err != nil {
			return -1, err
		}
		first.StreamJson = m
	}
	if err := stream.Send(first); err != nil {
		return -1, err
	}
	unread := make(chan error, 1)
	if stdin != nil {
		go func() {
			buf := make([]byte, 32*1024)
			for {
				n, rerr := stdin.Read(buf)
				if n > 0 {
					data := spec.Base64(base64.StdEncoding.EncodeToString(buf[:n]))
					m, merr := json.Marshal(spec.StreamWire{Chunk: &spec.StreamChunk{Stream: "stdin", Data: data}})
					if merr != nil || stream.Send(&pb.TerminalFrame{StreamJson: m}) != nil {
						return
					}
				}
				if errors.Is(rerr, io.EOF) {
					_ = stream.CloseSend()
					return
				}
				if rerr != nil {
					unread <- fmt.Errorf("exec: read the input of the command: %w", rerr)
					cancel()
					return
				}
			}
		}()
	}
	exit, sawExit := 0, false
	for {
		frame, rerr := stream.Recv()
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			select {
			case err := <-unread:
				return -1, err
			default:
				return -1, callerror.Received(rerr, nil)
			}
		}
		var m spec.StreamWire
		if merr := climodel.DecodeReceivedJSON("#Stream", frame.GetStreamJson(), &m); merr != nil {
			return -1, fmt.Errorf("exec: %w", callerror.Errorf("invalid", "%v", merr))
		}
		switch {
		case m.Chunk != nil:
			w := stdout
			if m.Chunk.Stream == "stderr" {
				w = stderr
			}
			data, derr := base64.StdEncoding.DecodeString(string(m.Chunk.Data))
			if derr != nil {
				return -1, fmt.Errorf("exec: %w", callerror.Errorf("invalid", "#StreamChunk.data: %v", derr))
			}
			if w != nil {
				_, _ = w.Write(data)
			}
		case m.Exit != nil:
			exit, sawExit = int(m.Exit.Exit_status), true
		}
	}
	if !sawExit {
		return -1, errors.New("exec: the stream ended without an exit status")
	}
	return exit, nil
}

// RunSystem runs a root script on the venue; a non-zero exit is a failure.
func (e *Executor) RunSystem(ctx context.Context, script string, _ []byte) error {
	_, err := e.output(ctx, script, "root")
	return err
}

// RunUser runs an unprivileged script on the venue; a non-zero exit is a failure.
func (e *Executor) RunUser(ctx context.Context, script string, _ []byte) error {
	_, err := e.output(ctx, script, "")
	return err
}

// output runs script and returns what it wrote to stdout. A non-zero exit is an error with the status and what the
// command said on stderr.
func (e *Executor) output(ctx context.Context, script string, runAs spec.Account) (string, error) {
	return e.outputInput(ctx, script, runAs, nil)
}

// outputInput is output for a command that reads stdin.
func (e *Executor) outputInput(ctx context.Context, script string, runAs spec.Account, stdin io.Reader) (string, error) {
	stdout, stderr, exit, err := e.execCollect(ctx, script, runAs, stdin)
	if err != nil {
		return "", err
	}
	if exit == 0 {
		return stdout, nil
	}
	if said := strings.TrimSpace(stderr); said != "" {
		return "", fmt.Errorf("command exited %d: %s", exit, said)
	}
	return "", fmt.Errorf("command exited %d", exit)
}

// shellQuote wraps s in single quotes for `sh -c`, escaping embedded single quotes: a path that
// names a `${NAME}` substitution may contain `$`, a backtick or a space, and none of them is
// expanded when it arrives quoted (D-SCH-7).
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// PutFile places content at a path on the venue, as root when ownerRoot is set. The content is the command's input
// (D-PROTO-10) and never an argument: an argument holds 128 KiB at most, and every user of the venue reads it.
func (e *Executor) PutFile(ctx context.Context, remotePath string, content []byte, mode uint32, ownerRoot bool) error {
	var user spec.Account
	if ownerRoot {
		user = "root"
	}
	path := shellQuote(remotePath)
	script := fmt.Sprintf("mkdir -p \"$(dirname -- %[1]s)\" && cat > %[1]s && chmod %[2]o %[1]s", path, mode)
	_, err := e.outputInput(ctx, script, user, bytes.NewReader(content))
	return err
}

// RunCapture runs a command on the venue and returns stdout/stderr/exit separately.
func (e *Executor) RunCapture(ctx context.Context, script string) (stdout, stderr string, exit int, err error) {
	return e.RunCaptureAs(ctx, script, "")
}

// RunCaptureAs is RunCapture as a user of the venue: the `run_as` of the step it serves (D-VERB-3).
func (e *Executor) RunCaptureAs(ctx context.Context, script string, user spec.Account) (stdout, stderr string, exit int, err error) {
	return e.execCollect(ctx, script, user, nil)
}

// RunCaptureInput is RunCaptureAs with an input: the command reads it on its stdin, up to its end. A secret goes this
// way, because every user of the venue can read the arguments of a command.
func (e *Executor) RunCaptureInput(ctx context.Context, script string, user spec.Account, input io.Reader) (stdout, stderr string, exit int, err error) {
	return e.execCollect(ctx, script, user, input)
}

// RunInteractive runs a command wired to the operator's live terminal.
func (e *Executor) RunInteractive(ctx context.Context, script string) (int, error) {
	in, out, errw := e.terminal()
	return e.exec(ctx, script, "", in, out, errw)
}

// RunStream runs a command streaming stdout/stderr live, with no stdin.
func (e *Executor) RunStream(ctx context.Context, script string) (int, error) {
	_, out, errw := e.terminal()
	return e.exec(ctx, script, "", nil, out, errw)
}

// VenueHasTool reports whether tool is on PATH on the venue.
func (e *Executor) VenueHasTool(ctx context.Context, tool string) bool {
	_, _, exit, err := e.RunCapture(ctx, "command -v "+tool+" >/dev/null 2>&1")
	return err == nil && exit == 0
}

// VenueCapture runs a command and returns stdout, surfacing stderr on a non-zero exit.
func (e *Executor) VenueCapture(ctx context.Context, script string) (string, error) {
	return e.output(ctx, script, "")
}

// VenueRunSilent runs a command discarding output, returning an error on a non-zero exit.
func (e *Executor) VenueRunSilent(ctx context.Context, script string) error {
	_, err := e.output(ctx, script, "")
	return err
}

// GetFile reads a venue file back (asRoot reads it via sudo).
func (e *Executor) GetFile(ctx context.Context, path string, asRoot bool) ([]byte, error) {
	script := fmt.Sprintf("base64 < %s", shellQuote(path))
	var user spec.Account
	if asRoot {
		user = "root"
	}
	stdout, err := e.output(ctx, script, user)
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(strings.TrimSpace(stdout))
}

func (e *Executor) execCollect(ctx context.Context, script string, runAs spec.Account, stdin io.Reader) (stdout, stderr string, exit int, err error) {
	var out, errOut strings.Builder
	exit, err = e.exec(ctx, script, runAs, stdin, &out, &errOut)
	return out.String(), errOut.String(), exit, err
}

// callHeaderJSON returns the served call's header encoded for header_json (D-PROTO-12), or nil
// when the call was not threaded on ctx.
func callHeaderJSON(ctx context.Context) []byte {
	if h, ok := CallHeaderFromContext(ctx); ok {
		return h.json()
	}
	return nil
}

// Forward asks core for a port of the venue, on host or, when that is empty, on the venue's
// loopback, and returns the address that reaches it from here until the call being served ends
// (D-VENUE-5).
func (e *Executor) Forward(ctx context.Context, host spec.Hostname, port spec.Port) (spec.Address, error) {
	in, err := json.Marshal(spec.ForwardInput{Identity: spec.Ref(e.identity), Host: cmp.Or(host, "127.0.0.1"), Port: port})
	if err != nil {
		return "", fmt.Errorf("encode #ForwardInput: %w", err)
	}
	r, err := e.client.Forward(ctx, &pb.ForwardInput{Forward: in, HeaderJson: callHeaderJSON(ctx)})
	if err := callerror.Received(err, nil); err != nil {
		return "", err
	}
	out, err := received[spec.ForwardOutput]("#ForwardOutput", r.GetForward())
	return out.Address, err
}

// Get is the host `get` (DESIGN §4.6): one entry by its store key.
func (e *Executor) Get(ctx context.Context, key spec.StoreKeyWire) (spec.StoreValueWire, error) {
	in, err := json.Marshal(key)
	if err != nil {
		return spec.StoreValueWire{}, fmt.Errorf("encode #StoreKey: %w", err)
	}
	r, err := e.client.Get(ctx, &pb.GetInput{Get: in, HeaderJson: callHeaderJSON(ctx)})
	if err := callerror.Received(err, nil); err != nil {
		return spec.StoreValueWire{}, err
	}
	if err := sameStore(in, r.GetGet()); err != nil {
		return spec.StoreValueWire{}, err
	}
	return received[spec.StoreValueWire]("#StoreValue", r.GetGet())
}

// received is an answer of the host, held to its definition (D-PROTO-6).
func received[T any](definition string, answer []byte) (T, error) {
	var out T
	if err := climodel.DecodeReceivedJSON(definition, answer, &out); err != nil {
		return *new(T), callerror.Errorf("invalid", "the answer of the host: %s", err)
	}
	return out, nil
}

// sameStore refuses a value of another store than the key names. A key and its value have the name of the store.
func sameStore(key, value []byte) error {
	var asked, got map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(key, &asked), json.Unmarshal(value, &got)); err != nil {
		return callerror.Errorf("invalid", "the answer of the host: #StoreValue: %s", err)
	}
	for store := range asked {
		if _, ok := got[store]; !ok {
			return callerror.Errorf("invalid", "the answer of the host: #StoreValue: it has no `%s`, which was asked for", store)
		}
	}
	return nil
}

// Put is the host `put` (DESIGN §4.6): one value written to the store its arm names.
func (e *Executor) Put(ctx context.Context, input spec.PutInputWire) (spec.PutOutput, error) {
	in, err := json.Marshal(input)
	if err != nil {
		return spec.PutOutput{}, fmt.Errorf("encode #PutInput: %w", err)
	}
	r, err := e.client.Put(ctx, &pb.PutInput{Put: in, HeaderJson: callHeaderJSON(ctx)})
	if err := callerror.Received(err, nil); err != nil {
		return spec.PutOutput{}, err
	}
	return received[spec.PutOutput]("#PutOutput", r.GetPut())
}

// List is the host `list` (D-PROTO-20): the names of the entries of a store.
func (e *Executor) List(ctx context.Context, store spec.ListInput) (spec.NameList, error) {
	in, err := json.Marshal(store)
	if err != nil {
		return spec.NameList{}, fmt.Errorf("encode #ListInput: %w", err)
	}
	r, err := e.client.List(ctx, &pb.ListInput{List: in, HeaderJson: callHeaderJSON(ctx)})
	if err := callerror.Received(err, nil); err != nil {
		return spec.NameList{}, err
	}
	return received[spec.NameList]("#NameList", r.GetList())
}

// Delete is the host `delete` (D-PROTO-20): one entry removed, named as a Get names it.
func (e *Executor) Delete(ctx context.Context, entry spec.DeleteInputWire) error {
	in, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode #DeleteInput: %w", err)
	}
	_, err = e.client.Delete(ctx, &pb.DeleteInput{Delete: in, HeaderJson: callHeaderJSON(ctx)})
	return callerror.Received(err, nil)
}

// Commit is the host `commit` row (DESIGN §4.6): the atomic state transaction a put cannot express.
func (e *Executor) Commit(ctx context.Context, input spec.CommitInput) error {
	in, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("encode #CommitInput: %w", err)
	}
	_, err = e.client.Commit(ctx, &pb.CommitInput{Commit: in, HeaderJson: callHeaderJSON(ctx)})
	return callerror.Received(err, nil)
}
