// Package transport holds the Unix-socket transport between core and an out-of-process plugin
// (DESIGN D-PROTO-1, D-PROTO-2): the plugin serves the one Charly method-table service on
// CHARLY_PLUGIN_SOCKET and reaches core's host service on CHARLY_HOST_SOCKET.
package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/opencharly/spec/proto"
)

const (
	socketDialRetry = 10 * time.Millisecond

	// PluginSocketEnv names the Unix socket where a plugin serves its Charly service (D-PROTO-2).
	PluginSocketEnv = "CHARLY_PLUGIN_SOCKET"
	// HostSocketEnv names the Unix socket where core serves the host rows for this plugin.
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

// Serve exposes a plugin's Charly service on CHARLY_PLUGIN_SOCKET (mode 0600) and blocks until
// core sends shutdown or the socket fails. A plugin may call it directly when it has no CLI mode:
//
//	func main() { transport.Serve(NewServer()) }
func Serve(srv pb.CharlyServer) {
	path := os.Getenv(PluginSocketEnv)
	if path == "" {
		fmt.Fprintln(os.Stderr, "transport: no plugin socket: CHARLY_PLUGIN_SOCKET is not set")
		os.Exit(1)
	}
	lis, err := net.Listen("unix", path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "transport: listen %s: %v\n", path, err)
		os.Exit(1)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = lis.Close()
		_ = os.Remove(path)
		fmt.Fprintf(os.Stderr, "transport: chmod %s: %v\n", path, err)
		os.Exit(1)
	}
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
			fmt.Fprintf(os.Stderr, "transport: serve %s: %v\n", path, err)
		}
	}
	_ = lis.Close()
	_ = os.Remove(path)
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

// Connect dials a plugin's Charly service at path (default CHARLY_PLUGIN_SOCKET), waiting for
// the socket to accept connections until ctx ends. The caller owns Close.
func Connect(ctx context.Context, path string) (*Conn, error) {
	if path == "" {
		path = os.Getenv(PluginSocketEnv)
	}
	if path == "" {
		return nil, errors.New("transport: no plugin socket: CHARLY_PLUGIN_SOCKET is not set")
	}
	if err := waitForSocket(ctx, path); err != nil {
		return nil, err
	}
	conn, err := grpc.NewClient("passthrough:///plugin",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", path)
		}),
	)
	if err != nil {
		return nil, err
	}
	return &Conn{Charly: pb.NewCharlyClient(conn), conn: conn}, nil
}

// waitForSocket waits until the Unix socket at path accepts a connection or ctx ends: the
// declared readiness wait of a plugin start (D-LAW-5).
func waitForSocket(ctx context.Context, path string) error {
	var lastErr error
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return fmt.Errorf("transport: wait for plugin socket %s: %w (last dial: %w)", path, ctx.Err(), lastErr)
			}
			return fmt.Errorf("transport: wait for plugin socket %s: %w", path, ctx.Err())
		case <-timer.C:
			c, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
			if err == nil {
				_ = c.Close()
				return nil
			}
			lastErr = err
			timer.Reset(socketDialRetry)
		}
	}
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
