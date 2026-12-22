package transport

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"

	"google.golang.org/grpc"

	pb "github.com/opencharly/spec/proto"
)

// largeMessage is over the 4 MiB a gRPC endpoint receives when nobody sets its limit.
var largeMessage = []byte(`{"config":"` + strings.Repeat("x", 5<<20) + `"}`)

// echoStub answers `get` with the input it received.
type echoStub struct{ pb.UnimplementedCharlyServer }

func (echoStub) Get(_ context.Context, in *pb.GetInput) (*pb.GetOutput, error) {
	return &pb.GetOutput{Get: in.GetGet()}, nil
}

// relayStub hands the input of `get` to the host service and answers with what the host returned.
type relayStub struct{ pb.UnimplementedCharlyServer }

func (relayStub) Get(ctx context.Context, in *pb.GetInput) (*pb.GetOutput, error) {
	host, err := HostClient()
	if err != nil {
		return nil, err
	}
	return host.Get(ctx, in)
}

func TestLargeMessageChild(t *testing.T) {
	if os.Getenv(PluginSocketEnv) == "" {
		return
	}
	Main(relayStub{}, func([]string) int { return 1 })
}

// A message is as large as the project it describes: it passes from core to a plugin, from the
// plugin to the host service, and back over both.
func TestLargeMessageBetweenCoreAndAPlugin(t *testing.T) {
	pluginCore, pluginEnd := socketPair(t)
	hostCore, hostEnd := socketPair(t)
	go func() {
		_ = ServeConn(hostCore, func(s *grpc.Server) { pb.RegisterCharlyServer(s, echoStub{}) })
	}()
	cmd := exec.Command(os.Args[0], "-test.run=^TestLargeMessageChild$")
	cmd.Env = []string{PluginSocketEnv + "=3", HostSocketEnv + "=4"}
	cmd.ExtraFiles = []*os.File{pluginEnd, hostEnd}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	conn, err := Connect(pluginCore)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	expectEcho(t, conn.Charly)
}

// A provider reached over a process's standard streams takes the same messages.
func TestLargeMessageOverAProcessConnection(t *testing.T) {
	near, far := net.Pipe()
	go func() {
		_ = ServeConn(far, func(s *grpc.Server) { pb.RegisterCharlyServer(s, echoStub{}) })
	}()
	cc, client, err := dialProviderConn(near, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cc.Close() }()
	expectEcho(t, client)
}

func expectEcho(t *testing.T, client pb.CharlyClient) {
	t.Helper()
	out, err := client.Get(t.Context(), &pb.GetInput{Get: largeMessage})
	if err != nil {
		t.Fatalf("a message of %d bytes: %v", len(largeMessage), err)
	}
	if string(out.GetGet()) != string(largeMessage) {
		t.Fatalf("sent %d bytes, got %d back", len(largeMessage), len(out.GetGet()))
	}
}
