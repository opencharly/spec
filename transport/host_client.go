package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/opencharly/spec/proto"
)

// firstInheritedFD is the lowest descriptor number a plugin inherits beyond the standard streams
// (D-PROTO-2: core passes exactly the two ends of the pairs, as descriptors 3 and 4).
const firstInheritedFD = 3

// hostClient is the one client of the host service of this process: the descriptor is one
// connected pair, so it carries one gRPC connection, shared by every caller for the life of the
// plugin process (D-PROTO-2).
var hostClient struct {
	mu     sync.Mutex
	client pb.CharlyClient
}

// HostClient returns the client for the host rows core serves for this plugin — `exec`, `forward`, `get`,
// `put`, `project`, `report`, `commit`, `audit` and the relay (D-PROTO-2, D-PROTO-13) — on the
// inherited descriptor CHARLY_HOST_SOCKET numbers. The first call builds the connection; every
// later call, concurrent ones included, returns the same client, and the connection ends with the
// plugin process. A call that fails builds nothing, so the next call tries again.
func HostClient() (pb.CharlyClient, error) {
	hostClient.mu.Lock()
	defer hostClient.mu.Unlock()
	if hostClient.client != nil {
		return hostClient.client, nil
	}
	conn, err := inheritedConn(HostSocketEnv)
	if err != nil {
		return nil, err
	}
	cc, err := dialConn("host", conn)
	if err != nil {
		return nil, err
	}
	hostClient.client = pb.NewCharlyClient(cc)
	return hostClient.client, nil
}

// inheritedConn builds the connection of the descriptor the variable env numbers: the plugin's end
// of one connected pair, which core created before it started the plugin (D-PROTO-2).
func inheritedConn(env string) (net.Conn, error) {
	v := os.Getenv(env)
	if v == "" {
		return nil, fmt.Errorf("transport: %s is not set: the process was not started by core (D-PROTO-2)", env)
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < firstInheritedFD {
		return nil, fmt.Errorf("transport: %s=%q is not an inherited descriptor number (%d or above)", env, v, firstInheritedFD)
	}
	f := os.NewFile(uintptr(n), env)
	if f == nil {
		return nil, fmt.Errorf("transport: %s=%d is not a descriptor of this process", env, n)
	}
	defer func() { _ = f.Close() }()
	conn, err := net.FileConn(f)
	if err != nil {
		return nil, fmt.Errorf("transport: %s=%d is not a connected socket: %w", env, n, err)
	}
	return conn, nil
}

// dialConn opens a gRPC client over the one connection conn. The connection is taken once: a
// connection that ends is not replaced, because no endpoint has a name to dial again.
func dialConn(name string, conn net.Conn) (*grpc.ClientConn, error) {
	var once sync.Once
	cc, err := grpc.NewClient("passthrough:///"+name,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			var c net.Conn
			once.Do(func() { c = conn })
			if c == nil {
				return nil, errors.New("transport: the connection to the " + name + " ended")
			}
			return c, nil
		}),
	)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return cc, nil
}
