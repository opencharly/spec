package transport

import (
	"context"
	"os"
	"strconv"
	"sync"
	"testing"

	"github.com/opencharly/spec/internal/boundtest"
	pb "github.com/opencharly/spec/proto"
	"google.golang.org/grpc"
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
	resetHostClient(t)
	hostCore, hostEnd := socketPair(t)
	serveHost(t, hostCore)
	t.Setenv(HostSocketEnv, strconv.Itoa(int(hostEnd.Fd())))

	client, err := HostClient()
	if err != nil {
		t.Fatalf("HostClient: %v", err)
	}
	out, err := client.Get(context.Background(), &pb.GetInput{Get: []byte(`{"config":{}}`)})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(out.GetGet()) != `{"config":{}}` {
		t.Fatalf("get returned %s", out.GetGet())
	}
}

func TestHostClientWithoutTheSocketNamesTheCause(t *testing.T) {
	resetHostClient(t)
	_ = os.Unsetenv(HostSocketEnv)
	if _, err := HostClient(); err == nil {
		t.Fatal("HostClient without CHARLY_HOST_SOCKET returned no error")
	}
}

// resetHostClient clears the process's shared host client around one test, so each test builds its
// own over its own pair.
func resetHostClient(t *testing.T) {
	t.Helper()
	hostClient.mu.Lock()
	hostClient.client = nil
	hostClient.mu.Unlock()
	t.Cleanup(func() {
		hostClient.mu.Lock()
		hostClient.client = nil
		hostClient.mu.Unlock()
	})
}

// A plugin calls the host on every call it serves, so HostClient is one client for the process:
// repeated and concurrent calls share it and every row answers over the one pair.
func TestHostClientIsOneClientForTheProcess(t *testing.T) {
	resetHostClient(t)
	hostCore, hostEnd := socketPair(t)
	serveHost(t, hostCore)
	t.Setenv(HostSocketEnv, strconv.Itoa(int(hostEnd.Fd())))

	first, err := HostClient()
	if err != nil {
		t.Fatalf("HostClient: %v", err)
	}
	const callers = 16
	clients := make([]pb.CharlyClient, callers)
	var wg sync.WaitGroup
	for i := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := HostClient()
			if err != nil {
				t.Errorf("HostClient call %d: %v", i, err)
				return
			}
			clients[i] = c
			if _, err := c.Get(context.Background(), &pb.GetInput{Get: []byte(`{"config":{}}`)}); err != nil {
				t.Errorf("get on call %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	for i, c := range clients {
		if c != first {
			t.Fatalf("HostClient call %d returned a different client", i)
		}
	}
	if _, err := first.Get(context.Background(), &pb.GetInput{Get: []byte(`{"config":{}}`)}); err != nil {
		t.Fatalf("get after the concurrent calls: %v", err)
	}
}

// A failed call builds nothing: the next call, with the descriptor now numbered, succeeds.
func TestHostClientRetriesAfterAFailedCall(t *testing.T) {
	resetHostClient(t)
	t.Setenv(HostSocketEnv, "")
	if _, err := HostClient(); err == nil {
		t.Fatal("HostClient with no descriptor returned no error")
	}
	hostCore, hostEnd := socketPair(t)
	serveHost(t, hostCore)
	t.Setenv(HostSocketEnv, strconv.Itoa(int(hostEnd.Fd())))
	client, err := HostClient()
	if err != nil {
		t.Fatalf("HostClient after a failed call: %v", err)
	}
	// The call completes the connection's handshake; a server stopped before its client ever
	// spoke waits for the handshake deadline.
	if _, err := client.Get(context.Background(), &pb.GetInput{Get: []byte(`{"config":{}}`)}); err != nil {
		t.Fatalf("get after a failed call: %v", err)
	}
}

// ServeConn serves the host rows on core's end of a pair: a plugin reaches them through
// HostClient on the other end, and closing core's end stops the serve (D-PROTO-2).
func TestServeConnServesTheHostRowsUntilTheConnectionCloses(t *testing.T) {
	resetHostClient(t)
	hostCore, hostEnd := socketPair(t)
	served := make(chan error, 1)
	go func() {
		served <- ServeConn(hostCore, func(s *grpc.Server) { pb.RegisterCharlyServer(s, hostStub{}) })
	}()
	t.Setenv(HostSocketEnv, strconv.Itoa(int(hostEnd.Fd())))
	client, err := HostClient()
	if err != nil {
		t.Fatalf("HostClient: %v", err)
	}
	out, err := client.Get(context.Background(), &pb.GetInput{Get: []byte(`{"config":{}}`)})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(out.GetGet()) != `{"config":{}}` {
		t.Fatalf("get returned %s", out.GetGet())
	}
	// A process that was not handed the descriptor is refused while the serve is live.
	resetHostClient(t)
	t.Setenv(HostSocketEnv, "")
	if _, err := HostClient(); err == nil {
		t.Fatal("HostClient with no descriptor returned no error while ServeConn was live")
	}
	_ = hostCore.Close()
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("ServeConn returned %v after its connection closed", err)
		}
	case <-boundtest.Limit(t):
		t.Fatal("ServeConn did not return after its connection closed")
	}
}
