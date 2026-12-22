package transport

import (
	"math"

	"google.golang.org/grpc"
)

// maxMessageSize is what an endpoint of this package receives in one message: the most gRPC can
// count. Both ends are charly's own on a private connection, and a message is as large as the
// project it describes, so no smaller number is right.
const maxMessageSize = math.MaxInt32

// newServer is a gRPC server that receives messages up to maxMessageSize.
func newServer(opts ...grpc.ServerOption) *grpc.Server {
	return grpc.NewServer(append([]grpc.ServerOption{grpc.MaxRecvMsgSize(maxMessageSize)}, opts...)...)
}

// newClient is a gRPC client that receives answers up to maxMessageSize.
func newClient(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	return grpc.NewClient(target, append([]grpc.DialOption{grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(maxMessageSize))}, opts...)...)
}
