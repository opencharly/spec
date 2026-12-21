package transport

import (
	"context"
	"os"
	"strconv"
	"testing"

	pb "github.com/opencharly/spec/proto"
)

// hostStub answers the `get` row with a fixed value, so the round trip through
// the host descriptor is visible.
type hostStub struct {
	pb.UnimplementedCharlyServer
}

func (hostStub) Get(context.Context, *pb.GetInput) (*pb.GetOutput, error) {
	return &pb.GetOutput{Get: []byte(`{"config":{}}`)}, nil
}

// D-PROTO-2, D-PROTO-13: a plugin reaches the host's rows through the descriptor core inherits to it.
func TestHostClientDialsTheHostService(t *testing.T) {
	hostCore, hostEnd := socketPair(t)
	serveHost(t, hostCore)
	t.Setenv(HostSocketEnv, strconv.Itoa(int(hostEnd.Fd())))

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
	_ = os.Unsetenv(HostSocketEnv)
	if _, _, err := HostClient(); err == nil {
		t.Fatal("HostClient without CHARLY_HOST_SOCKET returned no error")
	}
}
