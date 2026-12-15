package transport

import (
	"context"
	"errors"
	"net"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/opencharly/spec/proto"
)

// hostSocketEnv is where core tells a plugin its host service listens (D-PROTO-2).
const hostSocketEnv = "CHARLY_HOST_SOCKET"

// HostClient dials the service core serves for this plugin at CHARLY_HOST_SOCKET and returns the
// client for the host rows — `exec`, `get`, `put` and the relay (D-PROTO-13). The caller owns the
// connection and closes it when the plugin stops.
func HostClient() (pb.CharlyClient, *grpc.ClientConn, error) {
	path := os.Getenv(hostSocketEnv)
	if path == "" {
		return nil, nil, errors.New("transport: no host service: CHARLY_HOST_SOCKET is not set (the plugin is not served by core)")
	}
	conn, err := grpc.NewClient("passthrough:///host",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", path)
		}),
	)
	if err != nil {
		return nil, nil, err
	}
	return pb.NewCharlyClient(conn), conn, nil
}
