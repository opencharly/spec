// Package transport (github.com/opencharly/spec/transport, #55 step1) provides
// transport-neutral gRPC connections to Charly targets. This file holds the
// go-plugin serve/dispense surface relocated from the github.com/opencharly/sdk
// root package: the handshake, the Serve/PluginMap/Conn trio, and the channel
// streaming types an out-of-process plugin + the charly host share over the
// broker. It is a fabric slice of the spec contract module — a host primitive a
// plugin cannot hold as a shared library (the gRPC dial/serve over the go-plugin
// stdio carrier) — so by #55 Rule 1 it lives in a contained spec slice whose
// only heavy dep is google.golang.org/grpc + hashicorp/go-plugin + spec/proto
// (Rule 2). charly core imports this slice INSTEAD of the sdk root; the sdk
// root keeps a thin re-export during cutover then is deleted.
package transport

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	plugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"

	pb "github.com/opencharly/spec/proto"
)

// DispenseKey is the single go-plugin plugin name; charly serves/dispenses ONE
// gRPC plugin exposing the one method-table service (D-PROTO-1).
const DispenseKey = "charly"

// Handshake is the magic-cookie handshake charly and every plugin MUST share. A
// plugin server refuses to serve unless launched with CHARLY_PLUGIN set, so a
// plugin binary run by hand prints the "not meant to be executed directly" notice
// instead of hanging.
//
// ProtocolVersion is hashicorp/go-plugin's OWN transport-family negotiation: its
// checkProtoVersion runs at Connect, before Describe. The value is FROZEN at 2 and
// MUST NOT be changed without rebuilding every plugin binary — go-plugin refuses a
// plugin whose advertised version differs, and that would break plugins whose
// WIREFRAME is perfectly compatible. It is NOT the wireframe gate: the wireframe
// contract is the CUE schema a plugin serves over Describe and the host splices onto
// its base (registerPluginUnitSchema), where a real capability gap is a hard schema
// error.
var Handshake = plugin.HandshakeConfig{
	ProtocolVersion:  2,
	MagicCookieKey:   "CHARLY_PLUGIN",
	MagicCookieValue: "charly-plugin-v1",
}

// ServedBroker is the go-plugin GRPCBroker captured when this plugin's gRPC
// server starts (grpcPlugin.GRPCServer). A deploy/step/builder plugin dials the
// host's E3b reverse-channel ExecutorService through it. One broker per plugin
// process (go-plugin's model), so a package var is the natural home. Exported so
// the sdk package's executor/checkverb helpers can read it after relocation.
var ServedBroker *plugin.GRPCBroker

// IsServeMode reports whether this process was launched by charly as a go-plugin gRPC
// SERVER (the handshake magic-cookie env is present) rather than invoked directly as a
// CLI. charly sets the cookie ONLY when it execs a plugin to connect over gRPC
// (LocalTransport, for a verb/kind/deploy/step/builder capability); a COMMAND plugin
// fork/exec'd as a CLI passthrough (charly's syscall.Exec command dispatch strips the
// cookie) sees it absent and runs in CLI mode. The single switch a dual-mode plugin's
// main() pivots on.
func IsServeMode() bool {
	return os.Getenv(Handshake.MagicCookieKey) == Handshake.MagicCookieValue
}

// Main is the dual-mode entry point a plugin's main() delegates to. In SERVE mode
// (charly launched it over go-plugin gRPC) it serves the plugin's rows of the one
// method-table service (D-PROTO-1). Otherwise the plugin was fork/exec'd by charly's
// COMMAND dispatch (or run by hand) and owns real terminal stdio/TTY: cli runs the
// command's work with os.Args[1:], its int return becoming the process exit code.
//
//	func main() { transport.Main(&plugin{}, cliMain) }
func Main(srv pb.CharlyServer, cli func(args []string) int) {
	if IsServeMode() {
		Serve(srv)
		return
	}
	os.Exit(cli(os.Args[1:]))
}

// Serve exposes a plugin's Provider + PluginMeta services over go-plugin gRPC and
// blocks serving. The host reaps it on exit by killing the client connection
// (providerRegistry.Close → client.Kill, sending the gRPC Shutdown that stops
// this server); go-plugin's server has no parent-death detection of its own, so
// watchParentDeath is the backstop that self-terminates this process if the host
// dies without reaping (crash / SIGKILL / os.Exit) — preventing orphaned
// `__plugin serve` processes. The serve half of Main (a verb/kind/deploy/step/
// builder plugin with no CLI mode may call it directly):
//
//	func main() { transport.Serve(&myProvider{}, &myMeta{}) }
func Serve(srv pb.CharlyServer) {
	watchParentDeath()
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: Handshake,
		Plugins:         PluginMap(srv),
		GRPCServer:      plugin.DefaultGRPCServer,
	})
}

// PluginMap builds the go-plugin PluginSet for the dispense key. The server side passes
// the one service implementation; the client side (charly connecting) passes nil and
// receives a *Conn from the dispense.
func PluginMap(srv pb.CharlyServer) plugin.PluginSet {
	return plugin.PluginSet{DispenseKey: &grpcPlugin{srv: srv}}
}

type grpcPlugin struct {
	plugin.NetRPCUnsupportedPlugin
	srv pb.CharlyServer
}

func (p *grpcPlugin) GRPCServer(broker *plugin.GRPCBroker, s *grpc.Server) error { //nolint:unparam // go-plugin GRPCPlugin mandates the error return
	ServedBroker = broker // E3b: a deploy/step/builder call dials the host's Charly service through this
	pb.RegisterCharlyServer(s, p.srv)
	return nil
}

func (p *grpcPlugin) GRPCClient(_ context.Context, broker *plugin.GRPCBroker, c *grpc.ClientConn) (interface{}, error) { //nolint:unparam // go-plugin GRPCPlugin mandates the (any,error) return
	return &Conn{Charly: pb.NewCharlyClient(c), Broker: broker}, nil
}

// Conn is the dispensed client handle — charly's side of a connected plugin.
type Conn struct {
	Charly pb.CharlyClient
	// Broker is this connection's go-plugin GRPCBroker — the host's handle to stand up
	// the E3b reverse-channel ExecutorService a deploy/step/builder plugin dials back
	// to. Nil for an in-proc transport (no reverse channel needed).
	Broker *plugin.GRPCBroker
}

// parentWatchInterval is how often the orphan backstop polls the parent PID.
// Named (not a magic literal) per CLAUDE.md R4; it bounds the worst-case delay
// between the host dying and an orphaned plugin self-terminating.
const parentWatchInterval = 2 * time.Second

// watchParentDeath starts the orphan backstop: a goroutine that self-exits this
// plugin process when its parent — the charly host that spawned it — dies.
// See the long comment in sdk/parentwatch.go (now relocated here) for the leak
// it prevents and why it does not break the unbounded credential await-unlock RPC.
func watchParentDeath() {
	ppid := os.Getppid()
	if ppid <= 1 {
		return
	}
	go runParentWatch(ppid, parentWatchInterval, os.Getppid, func() { os.Exit(0) })
}

// runParentWatch polls getppid every interval and calls onOrphaned exactly once,
// the moment the parent PID differs from startPPID (the parent died → this
// process was reparented). Extracted from watchParentDeath so tests drive it
// with injected fakes — no real fork required.
func runParentWatch(startPPID int, interval time.Duration, getppid func() int, onOrphaned func()) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		if getppid() != startPPID {
			onOrphaned()
			return
		}
	}
}

// CopyChannel relays frames until EOF or cancellation. It is intentionally a
// byte-preserving transport primitive; it does not inspect agent or terminal
// payloads.
func CopyChannel(dst interface{ Send(*pb.ChannelFrame) error }, src interface {
	Recv() (*pb.ChannelFrame, error)
}) error {
	for {
		frame, err := src.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := dst.Send(frame); err != nil {
			return err
		}
	}
}
