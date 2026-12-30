package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/opencharly/spec/internal/boundtest"
	"github.com/opencharly/spec/spec"
)

// anEcho is a program on a port of this machine's loopback: it sends back what it is sent.
func anEcho(t *testing.T) (spec.Hostname, spec.Port) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				_, _ = io.Copy(conn, conn)
				_ = conn.Close()
			}()
		}
	}()
	return hostAndPort(t, listener.Addr().String())
}

func theAddress(host spec.Hostname, port spec.Port) spec.Address {
	return spec.Address(net.JoinHostPort(string(host), strconv.Itoa(int(port))))
}

func hostAndPort(t *testing.T, address string) (spec.Hostname, spec.Port) {
	t.Helper()
	at, err := netip.ParseAddrPort(address)
	if err != nil {
		t.Fatal(err)
	}
	return spec.Hostname(at.Addr().String()), spec.Port(at.Port())
}

// echoed fails unless the program at address sends back what it is sent.
func echoed(t *testing.T, address spec.Address, sent []byte) error {
	t.Helper()
	conn, err := net.Dial("tcp", string(address))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	bounded(t, conn)
	go func() { _, _ = conn.Write(sent) }()
	got := make([]byte, len(sent))
	if _, err := io.ReadFull(conn, got); err != nil {
		return err
	}
	if !bytes.Equal(got, sent) {
		return fmt.Errorf("%d bytes came back changed", len(sent))
	}
	return nil
}

// TestForwardReachesAPortOfAVenue from this machine, for as long as the context of the call lasts, with many connections
// at once and with more data than a pipe holds.
func TestForwardReachesAPortOfAVenue(t *testing.T) {
	host, port := anEcho(t)
	big := bytes.Repeat([]byte("0123456789abcdef\x00\xff"), 1<<16)
	for name, venue := range inputVenues(t) {
		ctx, end := context.WithCancel(t.Context())
		address, err := Forward(ctx, venue, host, port)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := echoed(t, address, big); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		var clients sync.WaitGroup
		for range 10 {
			clients.Go(func() {
				if err := echoed(t, address, []byte("ping")); err != nil {
					t.Errorf("%s, one of ten at once: %v", name, err)
				}
			})
		}
		clients.Wait()
		end()
		if direct := address == theAddress(host, port); direct != (name == "this machine") {
			t.Errorf("%s: the address is %s, and the port is %s:%d", name, address, host, port)
		} else if !direct {
			boundtest.Until(t, name+": the port is open after the call", func() bool {
				conn, err := net.Dial("tcp", string(address))
				if err == nil {
					_ = conn.Close()
				}
				return err != nil
			})
		}
	}
}

// bounded ends each read and write of conn at the limit of the test, with a timeout. The call that forwards has no limit
// of its own in these tests: it would close the connection first, as if all were well.
func bounded(t *testing.T, conn net.Conn) {
	t.Helper()
	context.AfterFunc(within(t), func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
}

// TestAConnectionToAClosedPortCloses, by which a client tells that nothing listens there.
func TestAConnectionToAClosedPortCloses(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, port := hostAndPort(t, listener.Addr().String())
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	for name, venue := range inputVenues(t) {
		if name == "this machine" {
			continue
		}
		address, err := Forward(t.Context(), venue, host, port)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := echoed(t, address, []byte("ping")); err == nil || os.IsTimeout(err) {
			t.Errorf("%s: %v, want a connection that ends", name, err)
		}
	}
}

// aTool puts a program of this name before those of the machine.
func aTool(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

// aSmallContainer makes `podman` enter a place that has the programs of the directory it returns, which are `sh` and `dd`
// alone: with these a venue gets its script.
func aSmallContainer(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, tool := range []string{"sh", "dd"} {
		at, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(at, filepath.Join(dir, tool)); err != nil {
			t.Fatal(err)
		}
	}
	aTool(t, "podman", "while [ \"$1\" != web ]; do shift; done\nshift\nPATH="+dir+" exec \"$@\"\n")
	return dir
}

// TestForwardSaysWhatIsMissing in place of an address that reaches nothing.
func TestForwardSaysWhatIsMissing(t *testing.T) {
	venues := inputVenues(t)
	aSmallContainer(t)
	if address, err := Forward(t.Context(), venues["a container"], "127.0.0.1", 1); err == nil || !strings.Contains(err.Error(), "neither bash nor the nc of busybox is there") {
		t.Errorf("a container with no program: %q, %v", address, err)
	}
	aTool(t, "podman", "echo 'Error: no such container' >&2\nexit 125\n")
	if address, err := Forward(t.Context(), venues["a container"], "127.0.0.1", 1); err == nil || !strings.Contains(err.Error(), "no such container") || strings.Contains(err.Error(), "no program") {
		t.Errorf("a container that is gone: %q, %v", address, err)
	}
	aTool(t, "ssh", "echo 'no route to host' >&2\nexit 255\n")
	for _, name := range []string{"a guest", "a container in a guest"} {
		if address, err := Forward(t.Context(), venues[name], "127.0.0.1", 1); err == nil || !strings.Contains(err.Error(), "no route to host") {
			t.Errorf("%s that is not there: %q, %v", name, address, err)
		}
	}
}

// lastDescriptor is a venue that answers when this process can open no further file, until the test ends.
type lastDescriptor struct {
	ShellExecutor
	t *testing.T
}

func (l lastDescriptor) RunCapture(context.Context, string) (string, string, int, error) {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		l.t.Fatal(err)
	}
	none := limit
	none.Cur = 0
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &none); err != nil {
		l.t.Fatal(err)
	}
	l.t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
			l.t.Error(err)
		}
	})
	return "", "", 0, nil
}

// TestNoPortOfThisMachineIsNoAddress, and the caller hears why.
func TestNoPortOfThisMachineIsNoAddress(t *testing.T) {
	if address, err := Forward(t.Context(), lastDescriptor{t: t}, "127.0.0.1", 1); !errors.Is(err, syscall.EMFILE) || address != "" {
		t.Errorf("%q, %v", address, err)
	}
}

// TestAConnectionToAVenueThatWentAwayCloses, and the next one does not wait for it.
func TestAConnectionToAVenueThatWentAwayCloses(t *testing.T) {
	host, port := anEcho(t)
	venues := inputVenues(t)
	for name, engine := range map[string]string{"a container": "podman", "a guest": "ssh"} {
		address, err := Forward(t.Context(), venues[name], host, port)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		aTool(t, engine, "echo 'Error: it is gone' >&2\nexit 125\n")
		for range 2 {
			if err := echoed(t, address, []byte("ping")); err == nil || os.IsTimeout(err) {
				t.Errorf("%s: %v, want a connection that ends", name, err)
			}
		}
	}
}

// TestWhatIsReachedOverSSH is each guest, and what is inside of it.
func TestWhatIsReachedOverSSH(t *testing.T) {
	venues := inputVenues(t)
	venues["a guest that a shell reaches"] = &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpSSH, Target: "test@guest"}}
	for name, venue := range venues {
		if got, want := overSSH(venue), strings.Contains(name, "guest"); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// imagesThatForward are two containers that have one of the two programs each.
func imagesThatForward(t *testing.T) map[string]spec.DeployExecutor {
	t.Helper()
	images, engine := t.TempDir(), t.TempDir()
	link := func(image, tool string) string {
		at, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if image != "" {
			if err := os.Symlink(at, filepath.Join(images, image, tool)); err != nil {
				t.Fatal(err)
			}
		}
		return at
	}
	venues := map[string]spec.DeployExecutor{}
	for _, image := range []string{"bash", "busybox"} {
		if err := os.Mkdir(filepath.Join(images, image), 0o700); err != nil {
			t.Fatal(err)
		}
		for _, tool := range []string{"sh", "dd"} {
			link(image, tool)
		}
		venues["an image with "+image] = &NestedExecutor{Parent: ShellExecutor{}, Jump: NestedJump{Kind: JumpContainerExec, Engine: "docker", Target: image}}
	}
	// The nc of a real busybox gives the connection to its program in the same way.
	busybox := "#!" + link("bash", "bash") + `
[ "$*" != "nc --help" ] || exit 0
[ "$1 $4" = "nc -e" ] && exec 3<>"/dev/tcp/$2/$3" || exit 1
shift 4
exec "$@" <&3 >&3 3>&-
`
	docker := "#!/bin/sh\nwhile [ ! -d '" + images + "'/\"$1\" ]; do shift; done\nPATH='" + images + "'/$1\nshift\nexec \"$@\"\n"
	for file, script := range map[string]string{filepath.Join(images, "busybox", "busybox"): busybox, filepath.Join(engine, "docker"): docker} {
		if err := os.WriteFile(file, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", engine+":"+os.Getenv("PATH"))
	return venues
}

// TestAnImageForwardsWithTheProgramItHas: bash or busybox.
func TestAnImageForwardsWithTheProgramItHas(t *testing.T) {
	host, port := anEcho(t)
	big := bytes.Repeat([]byte("0123456789abcdef\x00\xff"), 1<<16)
	for name, image := range imagesThatForward(t) {
		address, err := Forward(t.Context(), image, host, port)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := echoed(t, address, big); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestAConnectionThatTheFarSideClosesCloses, while the client still could send: many servers end an answer that way.
func TestAConnectionThatTheFarSideClosesCloses(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(conn, "hello")
			_ = conn.Close()
		}
	}()
	host, port := hostAndPort(t, listener.Addr().String())
	venues := imagesThatForward(t)
	maps.Copy(venues, inputVenues(t))
	for name, venue := range venues {
		address, err := Forward(t.Context(), venue, host, port)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		conn, err := net.Dial("tcp", string(address))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		bounded(t, conn)
		if got, err := io.ReadAll(conn); string(got) != "hello" || err != nil {
			t.Errorf("%s: %q, %v", name, got, err)
		}
		_ = conn.Close()
	}
}

// fullClients accepts clients that take 64 KiB and then nothing more: full is called when one is sent more.
type fullClients struct {
	net.Listener
	full func()
}

func (l fullClients) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	closed := make(chan struct{})
	return &fullClient{Conn: conn, full: l.full, closed: closed, end: sync.OnceFunc(func() { close(closed) })}, err
}

type fullClient struct {
	net.Conn
	taken     int
	full, end func()
	closed    chan struct{}
}

// Write waits, as one to a client that does not read does, until the connection is closed.
func (c *fullClient) Write(p []byte) (int, error) {
	if c.taken >= 1<<16 {
		c.full()
		<-c.closed
		return 0, net.ErrClosed
	}
	n, err := c.Conn.Write(p)
	c.taken += n
	return n, err
}

func (c *fullClient) Close() error {
	c.end()
	return c.Conn.Close()
}

// TestAConnectionEndsWithTheCall (D-PROTO-8) at both of its ends: one that waits, and one whose client does not read what
// the far side sends all the time.
func TestAConnectionEndsWithTheCall(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	began, ended := make(chan struct{}, 2), make(chan struct{}, 2) // the connections of the two clients, at the port
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				first := make([]byte, 4)
				_, err := io.ReadFull(conn, first)
				began <- struct{}{}
				for ; err == nil && string(first) == "more"; _, err = conn.Write(make([]byte, 1<<16)) {
				}
				_, _ = io.Copy(io.Discard, conn)
				_ = conn.Close()
				ended <- struct{}{}
			}()
		}
	}()
	host, port := hostAndPort(t, listener.Addr().String())
	venues := imagesThatForward(t)
	maps.Copy(venues, inputVenues(t))
	delete(venues, "this machine")
	for name, venue := range venues {
		ctx, end := context.WithCancel(t.Context())
		near, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		full := make(chan struct{})
		go joinEach(ctx, venue, joinCommand(host, port), fullClients{near, sync.OnceFunc(func() { close(full) })})
		clients := make([]net.Conn, 2)
		for i, says := range []string{"wait", "more"} {
			conn, err := net.Dial("tcp", near.Addr().String())
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			clients[i] = conn
			if _, err := io.WriteString(conn, says); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if _, err := io.ReadFull(clients[1], make([]byte, 1<<16)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		soon := func(signal <-chan struct{}, never string) {
			t.Helper()
			select {
			case <-signal:
			case <-boundtest.Limit(t):
				t.Fatalf("%s: %s", name, never)
			}
		}
		for range clients {
			soon(began, "a client does not reach the port")
		}
		soon(full, "the client that does not read is sent no more than it has read")
		end()
		for range clients {
			soon(ended, "the program at the port has a connection after the call")
		}
		boundtest.Until(t, name+": the client that does not read has a connection after the call", func() bool {
			_, err := io.WriteString(clients[1], "still here")
			return err != nil
		})
		for i, conn := range clients {
			bounded(t, conn)
			if _, err := io.Copy(io.Discard, conn); os.IsTimeout(err) {
				t.Errorf("%s: client %d has a connection after the call", name, i)
			}
			_ = conn.Close()
		}
	}
}

// TestAJoinThatIsAskedToStopEndsByItself, after its two programs: in a container nothing else may ask how they ended.
func TestAJoinThatIsAskedToStopEndsByItself(t *testing.T) {
	host, port := anEcho(t)
	for name := range imagesThatForward(t) {
		image := strings.TrimPrefix(name, "an image with ")
		join := exec.CommandContext(within(t), "docker", "exec", image, "sh", "-c", joinScript, string(host), strconv.Itoa(int(port)))
		join.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		in, err := join.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := join.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := join.Start(); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(in, "ping"); err != nil {
			t.Error(err)
		}
		got := make([]byte, 5)
		if _, err := io.ReadFull(out, got); err != nil || string(got) != "\nping" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
		if err := syscall.Kill(-join.Process.Pid, syscall.SIGTERM); err != nil {
			t.Error(err)
		}
		_, _ = io.Copy(io.Discard, out)
		_ = join.Wait()
		if !join.ProcessState.Exited() {
			t.Errorf("%s: it ended with %v", name, join.ProcessState)
		}
	}
}

// TestAConnectionThatDoesNotStartHoldsUpNoOther in a container, whose engine may hang for one command.
func TestAConnectionThatDoesNotStartHoldsUpNoOther(t *testing.T) {
	host, port := anEcho(t)
	address, err := Forward(t.Context(), inputVenues(t)["a container"], host, port)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := exec.LookPath("podman")
	if err != nil {
		t.Fatal(err)
	}
	hangs := filepath.Join(t.TempDir(), "hangs")
	aTool(t, "podman", "if mkdir '"+hangs+"' 2>/dev/null; then exec sleep infinity; fi\nexec '"+engine+"' \"$@\"\n")
	first, err := net.Dial("tcp", string(address))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	boundtest.Until(t, "the first one never began", func() bool {
		_, err := os.Stat(hangs)
		return err == nil
	})
	if err := echoed(t, address, []byte("ping")); err != nil {
		t.Error(err)
	}
}

// brokenListener accepts nothing, as when this process has no file descriptor left.
type brokenListener struct {
	net.Listener
	closed bool
}

func (*brokenListener) Accept() (net.Conn, error) { return nil, syscall.EMFILE }
func (l *brokenListener) Close() error            { l.closed = true; return nil }

// TestAClientIsRefusedWhenNoneIsAccepted, and does not wait at a port that nobody serves any more.
func TestAClientIsRefusedWhenNoneIsAccepted(t *testing.T) {
	listener := &brokenListener{}
	if joinEach(t.Context(), ShellExecutor{}, "", listener); !listener.closed {
		t.Error("the port is still open")
	}
}

// TestAForwardTakesTheConnectionsThatAServerWouldRefuse: a real sshd drops the logins that come together.
func TestAForwardTakesTheConnectionsThatAServerWouldRefuse(t *testing.T) {
	guest := aRealGuest(t)
	host, port := anEcho(t)
	address, err := Forward(t.Context(), guest, host, port)
	if err != nil {
		t.Fatal(err)
	}
	var clients sync.WaitGroup
	for range 40 {
		clients.Go(func() {
			if err := echoed(t, address, []byte("ping")); err != nil {
				t.Error(err)
			}
		})
	}
	clients.Wait()
}

// aRealGuest is this machine behind an sshd that refuses a login while it has another unfinished one.
func aRealGuest(t *testing.T) *SSHExecutor {
	t.Helper()
	sshd, err := exec.LookPath("sshd")
	if err != nil {
		t.Skip("no sshd is installed")
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, key := range []string{"host", "user"} {
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, key)).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, port := hostAndPort(t, listener.Addr().String())
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf("Port %d\nListenAddress %s\nHostKey %s/host\nAuthorizedKeysFile %s/user.pub\nPasswordAuthentication no\nKbdInteractiveAuthentication no\nUsePAM no\nStrictModes no\nPidFile none\nMaxStartups 1:100:1\n", port, host, dir, dir)
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "log")
	server := exec.CommandContext(t.Context(), sshd, "-D", "-f", filepath.Join(dir, "config"), "-E", log)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Wait() })
	boundtest.Until(t, "sshd does not listen", func() bool {
		said, err := os.ReadFile(log)
		return err == nil && strings.Contains(string(said), "Server listening")
	})
	return &SSHExecutor{User: me.Username, Host: string(host), Port: int(port), Args: []string{
		"-F", "none", "-i", filepath.Join(dir, "user"), "-o", "UserKnownHostsFile=" + filepath.Join(dir, "known"), "-o", "StrictHostKeyChecking=accept-new",
	}}
}
