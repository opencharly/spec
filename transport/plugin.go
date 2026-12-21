// Package transport holds the transport between core and an out-of-process plugin (DESIGN
// D-PROTO-1, D-PROTO-2): core creates two connected pairs of sockets before it starts the plugin;
// the plugin inherits one end of each, serves the one Charly method-table service on the end
// CHARLY_PLUGIN_SOCKET numbers and reaches core's host service on the end CHARLY_HOST_SOCKET numbers.
package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"google.golang.org/grpc"

	pb "github.com/opencharly/spec/proto"
)

const (
	// PluginSocketEnv holds the number of the plugin's own end of the pair on which it serves its
	// Charly service (D-PROTO-2).
	PluginSocketEnv = "CHARLY_PLUGIN_SOCKET"
	// HostSocketEnv holds the number of the plugin's own end of the pair on which it reaches the
	// host rows core serves for this plugin.
	HostSocketEnv = "CHARLY_HOST_SOCKET"
)

// Conn is core's connected handle to a plugin's Charly method-table service.
type Conn struct {
	Charly pb.CharlyClient
	conn   *grpc.ClientConn
}

// Close closes the plugin connection.
func (c *Conn) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// IsServeMode reports whether this process was started as a plugin server by core: D-PROTO-2
// names CHARLY_PLUGIN_SOCKET in its environment. Without it the binary was run directly (or as a
// CLI passthrough) and owns its terminal.
func IsServeMode() bool {
	return os.Getenv(PluginSocketEnv) != ""
}

// Main is the dual-mode entry point a plugin's main() delegates to. In serve mode (core started
// it as `<binary> serve` with CHARLY_PLUGIN_SOCKET) it serves the plugin's rows of the one
// Charly service on that socket (D-PROTO-1, D-PROTO-2). Otherwise it runs cli with os.Args[1:]
// and exits with its status.
func Main(srv pb.CharlyServer, cli func(args []string) int) {
	if IsServeMode() {
		Serve(srv)
		return
	}
	os.Exit(cli(os.Args[1:]))
}

// Serve exposes a plugin's Charly service on the inherited descriptor CHARLY_PLUGIN_SOCKET
// numbers and blocks until core sends shutdown or the connection closes. A plugin may call it
// directly when it has no CLI mode:
//
//	func main() { transport.Serve(NewServer()) }
func Serve(srv pb.CharlyServer) {
	conn, err := inheritedConn(PluginSocketEnv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	lis := newSingleConnListener(conn)
	watchParentDeath()
	wrapped := &shutdownServer{CharlyServer: srv, shutdown: make(chan struct{}, 1)}
	server := grpc.NewServer()
	pb.RegisterCharlyServer(server, wrapped)
	done := make(chan error, 1)
	go func() { done <- server.Serve(lis) }()
	select {
	case <-wrapped.shutdown:
		server.GracefulStop()
	case err := <-done:
		if err != nil && !errors.Is(err, net.ErrClosed) {
			fmt.Fprintf(os.Stderr, "transport: serve: %v\n", err)
		}
	}
	_ = lis.Close()
}

// shutdownServer answers the shutdown RPC itself: the plugin stops serving after the reply
// returns (D-PROTO-4).
type shutdownServer struct {
	pb.CharlyServer
	shutdown chan struct{}
}

func (s *shutdownServer) Shutdown(context.Context, *pb.Empty) (*pb.Empty, error) {
	select {
	case s.shutdown <- struct{}{}:
	default:
	}
	return &pb.Empty{}, nil
}

// Connect wraps core's own end of the pair to a plugin as the client of the plugin's Charly
// service. The caller owns Close, which closes the connection.
func Connect(conn net.Conn) (*Conn, error) {
	cc, err := dialConn("plugin", conn)
	if err != nil {
		return nil, err
	}
	return &Conn{Charly: pb.NewCharlyClient(cc), conn: cc}, nil
}

// parentWatchInterval is how often the orphan backstop polls the parent PID.
const parentWatchInterval = 2 * time.Second

// watchParentDeath starts the orphan backstop: a goroutine that self-exits this plugin process
// when its parent — the charly host that spawned it — dies.
func watchParentDeath() {
	ppid := os.Getppid()
	if ppid <= 1 {
		return
	}
	go runParentWatch(ppid, parentWatchInterval, os.Getppid, func() { os.Exit(0) })
}

// runParentWatch polls getppid every interval and calls onOrphaned exactly once, the moment the
// parent PID differs from startPPID (the parent died → this process was reparented). Extracted
// from watchParentDeath so tests drive it with injected fakes — no real fork required.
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
