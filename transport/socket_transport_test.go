package transport

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"google.golang.org/grpc"

	pb "github.com/opencharly/spec/proto"
)

// socketPair makes one connected pair of sockets: the end core keeps as a connection and the end
// a plugin inherits as a file (D-PROTO-2).
func socketPair(t *testing.T) (core net.Conn, plugin *os.File) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("socketpair: %v", err)
	}
	coreEnd := os.NewFile(uintptr(fds[0]), "core")
	defer func() { _ = coreEnd.Close() }()
	core, err = net.FileConn(coreEnd)
	if err != nil {
		t.Fatalf("core end: %v", err)
	}
	t.Cleanup(func() { _ = core.Close() })
	plugin = os.NewFile(uintptr(fds[1]), "plugin")
	t.Cleanup(func() { _ = plugin.Close() })
	return core, plugin
}

// serveHost serves the host rows on core's end of the host pair, as core does for a plugin.
func serveHost(t *testing.T, core net.Conn) {
	t.Helper()
	srv := grpc.NewServer()
	pb.RegisterCharlyServer(srv, hostStub{})
	go func() { _ = srv.Serve(newSingleConnListener(core)) }()
	t.Cleanup(srv.Stop)
}

// socketChildStub answers `get` with what the child inherited and what the host row returned.
type socketChildStub struct{ pb.UnimplementedCharlyServer }

type childReport struct {
	Env  []string `json:"env"`
	FDs  []string `json:"fds"`
	Dir  []string `json:"dir"`
	Host string   `json:"host"`
}

func (socketChildStub) Get(ctx context.Context, _ *pb.GetInput) (*pb.GetOutput, error) {
	var rep childReport
	rep.Env = os.Environ()
	if ents, err := os.ReadDir("/proc/self/fd"); err == nil {
		for _, e := range ents {
			if target, err := os.Readlink("/proc/self/fd/" + e.Name()); err == nil {
				rep.FDs = append(rep.FDs, target)
			}
		}
	}
	if ents, err := os.ReadDir("."); err == nil {
		for _, e := range ents {
			rep.Dir = append(rep.Dir, e.Name())
		}
	}
	client, conn, err := HostClient()
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	out, err := client.Get(ctx, &pb.GetInput{Get: []byte(`{"config":{}}`)})
	if err != nil {
		return nil, err
	}
	rep.Host = string(out.GetGet())
	raw, _ := json.Marshal(rep)
	return &pb.GetOutput{Get: raw}, nil
}

func TestSocketTransportChild(t *testing.T) {
	if os.Getenv(PluginSocketEnv) == "" {
		return
	}
	Main(socketChildStub{}, func([]string) int { return 1 })
}

// TestSocketTransport starts the test binary as a plugin child with an empty environment plus the
// two descriptor numbers and the two inherited ends of two connected pairs, calls the plugin on
// the first pair, lets it reach the host service served on the second, proves it inherited
// nothing else and created no file, and proves shutdown stops it (D-PROTO-1, D-PROTO-2, D-PROTO-4).
func TestSocketTransport(t *testing.T) {
	pluginCore, pluginEnd := socketPair(t)
	hostCore, hostEnd := socketPair(t)
	serveHost(t, hostCore)
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSocketTransportChild$")
	cmd.Dir = dir
	cmd.Env = []string{PluginSocketEnv + "=3", HostSocketEnv + "=4"}
	cmd.ExtraFiles = []*os.File{pluginEnd, hostEnd}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := Connect(pluginCore)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer func() { _ = conn.Close() }()
	out, err := conn.Charly.Get(ctx, &pb.GetInput{Get: []byte(`{}`)})
	if err != nil {
		t.Fatalf("get over the plugin pair: %v", err)
	}
	var rep childReport
	if err := json.Unmarshal(out.GetGet(), &rep); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	sort.Strings(rep.Env)
	want := []string{HostSocketEnv + "=4", PluginSocketEnv + "=3"}
	if strings.Join(rep.Env, "\n") != strings.Join(want, "\n") {
		t.Fatalf("plugin env = %v, want %v", rep.Env, want)
	}
	if rep.Host != `{"config":{}}` {
		t.Fatalf("host row answered %q through the host pair", rep.Host)
	}
	if len(rep.Dir) != 0 {
		t.Fatalf("plugin working directory holds %v, want no file", rep.Dir)
	}
	// Every descriptor is a socket, a pipe, a standard stream or a handle of the Go runtime (under
	// /proc and /sys): none names a file of the plugin's own, so no endpoint has a name in the
	// filesystem.
	for _, target := range rep.FDs {
		if strings.HasPrefix(target, "/") && target != "/dev/null" && !strings.HasPrefix(target, "/proc/") && !strings.HasPrefix(target, "/sys/") {
			t.Fatalf("plugin holds a descriptor on the file %s, descriptors %v", target, rep.FDs)
		}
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
}

func TestInheritedConnNamesTheCause(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "notasocket")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for name, val := range map[string]string{
		"unset":         "",
		"not a number":  "/tmp/plugin.sock",
		"standard fd":   "2",
		"not a socket":  strconv.Itoa(int(f.Fd())),
		"closed number": "999",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(PluginSocketEnv, val)
			if c, err := inheritedConn(PluginSocketEnv); err == nil {
				_ = c.Close()
				t.Fatalf("inheritedConn(%q) returned no error", val)
			}
		})
	}
}
