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
// gives the connection to a program: by itself it goes on after the far side has closed. Neither of them can close half of
// a connection: a far side that waits for the end of the input waits until the call ends.
const joinScript = `echo
if command -v bash >/dev/null 2>&1; then
exec bash -c 'exec 3<>"/dev/tcp/$0/$1" 4<&0 || exit 1; cat <&4 >&3 & cat <&3 4<&-; kill $!; wait' "$0" "$1"
fi
exec 4<&0 5>&1
exec busybox nc "$0" "$1" -e sh -c 'cat <&4 & cat >&5 4<&-; kill $!; wait'`

// canJoin fails in a venue that has neither of the two programs.
const canJoin = `command -v bash >/dev/null 2>&1 || busybox nc --help >/dev/null 2>&1 || { echo "neither bash nor the nc of busybox is there" >&2; exit 1; }`

// Forward is the address at which this machine reaches a TCP port of the venue, on the host that the venue knows by that
// name, until ctx ends (D-VENUE-5). For a shell of this machine it is that address itself. For any other venue it is a
// port of this machine's loopback, and each connection to it is one command in the venue: so a connection to a port
// where nothing listens opens, and closes at once. The commands start one after the other, because the ssh server of a
// guest refuses logins that come together (MaxStartups of sshd_config(5)); they run side by side.
func Forward(ctx context.Context, ex spec.DeployExecutor, host spec.Hostname, port spec.Port) (spec.Address, error) {
	to := strconv.Itoa(int(port))
	if _, here := ex.(ShellExecutor); here {
		return spec.Address(net.JoinHostPort(string(host), to)), nil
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
	script := "exec sh -c " + deployShellQuote(joinScript) + " " + deployShellQuote(string(host)) + " " + to
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return // ctx has ended
			}
			started := make(chan struct{})
			go func() {
				out := &afterFirstByte{Writer: conn, seen: sync.OnceFunc(func() { close(started) })}
				_, _ = ex.RunWith(ctx, script, spec.Stdio{In: conn, Out: out}) // the client sees its connection close
				out.seen()
				_ = conn.Close()
			}()
			<-started
		}
	}()
	return spec.Address(listener.Addr().String()), nil
}

// afterFirstByte calls seen at the first byte that is written to it, and hands on what comes after that byte.
type afterFirstByte struct {
	io.Writer
	seen    func()
	skipped bool
}

func (a *afterFirstByte) Write(p []byte) (int, error) {
	if a.skipped || len(p) == 0 {
		return a.Writer.Write(p)
	}
	a.skipped = true
	a.seen()
	n, err := a.Writer.Write(p[1:])
	return n + 1, err
}
