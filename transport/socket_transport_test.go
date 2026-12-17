package transport

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	pb "github.com/opencharly/spec/proto"
)

type socketChildStub struct{ pb.UnimplementedCharlyServer }

func (socketChildStub) Get(context.Context, *pb.GetInput) (*pb.GetOutput, error) {
	raw, _ := json.Marshal(os.Environ())
	return &pb.GetOutput{Get: raw}, nil
}

func TestSocketTransportChild(t *testing.T) {
	if os.Getenv(PluginSocketEnv) == "" {
		return
	}
	Main(socketChildStub{}, func([]string) int { return 1 })
}

// TestSocketTransport starts the test binary as a plugin child with only CHARLY_PLUGIN_SOCKET and
// CHARLY_HOST_SOCKET, dials the socket it serves, proves the child inherited no other environment,
// and proves shutdown stops it and removes the socket (D-PROTO-1, D-PROTO-2, D-PROTO-4).
func TestSocketTransport(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "specsock-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	pluginSock := filepath.Join(dir, "plugin.sock")
	hostSock := filepath.Join(dir, "host.sock")
	cmd := exec.Command(os.Args[0], "-test.run=^TestSocketTransportChild$")
	cmd.Env = []string{
		PluginSocketEnv + "=" + pluginSock,
		HostSocketEnv + "=" + hostSock,
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := Connect(ctx, pluginSock)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer func() { _ = conn.Close() }()
	out, err := conn.Charly.Get(ctx, &pb.GetInput{Get: []byte(`{}`)})
	if err != nil {
		t.Fatalf("get over plugin socket: %v", err)
	}
	var env []string
	if err := json.Unmarshal(out.GetGet(), &env); err != nil {
		t.Fatalf("decode env: %v", err)
	}
	sort.Strings(env)
	want := []string{PluginSocketEnv + "=" + pluginSock, HostSocketEnv + "=" + hostSock}
	sort.Strings(want)
	if strings.Join(env, "\n") != strings.Join(want, "\n") {
		t.Fatalf("plugin env = %v, want %v", env, want)
	}
	fi, err := os.Stat(pluginSock)
	if err != nil {
		t.Fatalf("stat plugin socket: %v", err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("plugin socket mode = %04o, want 0600", fi.Mode().Perm())
	}
	if _, err := conn.Charly.Shutdown(ctx, &pb.Empty{}); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	select {
	case err := <-wait:
		if err != nil {
			t.Fatalf("plugin child exit: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("plugin child did not stop on shutdown")
	}
	if _, err := os.Stat(pluginSock); !os.IsNotExist(err) {
		t.Fatalf("plugin socket %s remained after shutdown: %v", pluginSock, err)
	}
}
