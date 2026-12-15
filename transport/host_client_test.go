package transport

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/grpc"

	pb "github.com/opencharly/spec/proto"
)

// hostStub answers the `get` row with a fixed value, so the round trip through
// CHARLY_HOST_SOCKET is visible.
type hostStub struct {
	pb.UnimplementedCharlyServer
}

func (hostStub) Get(context.Context, *pb.GetInput) (*pb.GetOutput, error) {
	return &pb.GetOutput{Get: []byte(`{"config":{}}`)}, nil
}

// D-PROTO-2, D-PROTO-13: a plugin reaches the host's rows through the socket core names.
func TestHostClientDialsTheHostService(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.sock")
	srv := grpc.NewServer()
	pb.RegisterCharlyServer(srv, hostStub{})
	lis, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	t.Setenv(hostSocketEnv, path)

	client, conn, err := HostClient()
	if err != nil {
		t.Fatalf("HostClient: %v", err)
	}
	defer func() { _ = conn.Close() }()
	out, err := client.Get(context.Background(), &pb.GetInput{Get: []byte(`{"config":{}}`)})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(out.GetGet()) != `{"config":{}}` {
		t.Fatalf("get returned %s", out.GetGet())
	}
}

func TestHostClientWithoutTheSocketNamesTheCause(t *testing.T) {
	_ = os.Unsetenv(hostSocketEnv)
	if _, _, err := HostClient(); err == nil {
		t.Fatal("HostClient without CHARLY_HOST_SOCKET returned no error")
	}
}
