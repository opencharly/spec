package exec

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/opencharly/spec/spec"
)

// joinScript joins its stdin and stdout to a TCP connection to the port $1 of the host $0, until the far side closes, and
// says with one line that it runs. bash opens a connection itself, and a small image without bash has busybox, whose nc
// gives the connection to a program. No end of the input goes to the far side, because neither of them can close half of
// the connection: when a client is gone, its connection lasts until the far side closes it or the call ends. dd hands on
// what it reads at once, and the cat of busybox keeps it until there is more. The trap has the shell see its two programs
// end when the call is cut: in a container nothing else may, and then they stay in the list of processes.
const joinScript = `echo
if command -v bash >/dev/null 2>&1; then
exec bash -c 'trap : TERM; exec 3<>"/dev/tcp/$0/$1" 4<&0 || exit 1; dd bs=65536 status=none <&4 >&3 & dd bs=65536 status=none <&3 4<&-; kill $!; wait' "$0" "$1"
fi
exec 4<&0 5>&1
exec busybox nc "$0" "$1" -e sh -c 'trap : TERM; dd bs=65536 status=none <&4 & dd bs=65536 status=none >&5 4<&-; kill $!; wait'`

// canJoin fails in a venue that has neither of the two programs.
const canJoin = `command -v bash >/dev/null 2>&1 || busybox nc --help >/dev/null 2>&1 || { echo "neither bash nor the nc of busybox is there" >&2; exit 1; }`

// Forward is the address at which this machine reaches a TCP port of the venue, on the host that the venue knows by that
// name, until ctx ends (D-VENUE-5). For a shell of this machine it is that address itself. For any other venue it is a
// port of this machine's loopback, and each connection to it is one command in the venue: so a connection to a port
// where nothing listens opens, and closes at once.
func Forward(ctx context.Context, ex spec.DeployExecutor, host spec.Hostname, port spec.Port) (spec.Address, error) {
	if _, here := ex.(ShellExecutor); here {
		return spec.Address(net.JoinHostPort(string(host), strconv.Itoa(int(port)))), nil
	}
	_, said, exit, err := ex.RunCapture(ctx, canJoin)
	if err != nil {
		return "", err
	}
	if exit != 0 {
		return "", fmt.Errorf("no program of the venue opens a connection: %s", strings.TrimSpace(said))
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	context.AfterFunc(ctx, func() { _ = listener.Close() })
	go joinEach(ctx, ex, joinCommand(host, port), listener)
	return spec.Address(listener.Addr().String()), nil
}

// joinCommand joins its input and its output to the port.
func joinCommand(host spec.Hostname, port spec.Port) string {
	return "exec sh -c " + deployShellQuote(joinScript) + " " + deployShellQuote(string(host)) + " " + strconv.Itoa(int(port))
}

// joinEach runs script in the venue for each connection, until ctx ends or no more can be accepted: a client is refused
// then. In a guest the commands start one after the other, because its ssh server refuses logins that come together
// (MaxStartups of sshd_config(5)). They run side by side.
func joinEach(ctx context.Context, ex spec.DeployExecutor, script string, listener net.Listener) {
	defer func() { _ = listener.Close() }()
	inTurn := overSSH(ex)
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		started := make(chan struct{})
		go func() {
			defer context.AfterFunc(ctx, func() { _ = conn.Close() })() // also when the client does not read
			out := &afterFirstByte{Writer: conn, seen: sync.OnceFunc(func() { close(started) })}
			_, _ = ex.RunWith(ctx, script, spec.Stdio{In: conn, Out: out}) // the client sees its connection close
			out.seen()
			_ = conn.Close()
		}()
		if inTurn {
			<-started
		}
	}
}

// overSSH reports whether the way to the venue goes through ssh.
func overSSH(ex spec.DeployExecutor) bool {
	if nested, ok := ex.(*NestedExecutor); ok {
		return nested.Jump.Kind == JumpSSH || overSSH(nested.Parent)
	}
	_, guest := ex.(*SSHExecutor)
	return guest
}

// afterFirstByte calls seen at the first byte that is written to it, and hands on what comes after that byte. No write to
// it is empty.
type afterFirstByte struct {
	io.Writer
	seen    func()
	skipped bool
}

func (a *afterFirstByte) Write(p []byte) (int, error) {
	if a.skipped {
		return a.Writer.Write(p)
	}
	a.skipped = true
	a.seen()
	n, err := a.Writer.Write(p[1:])
	return n + 1, err
}
