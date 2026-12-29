package exec

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/opencharly/spec/spec"
)

// deploy_executor_nested.go — the composable executor that turns the
// flat EmitTarget interface into a recursive dispatcher.
//
// Every IR-consuming EmitTarget today (the local deploy target, the external vm deploy,
// PodDeployTarget) runs InstallStep primitives
// through a single DeployExecutor. When a deployment is nested inside
// another — a container inside a VM, a VM inside a container, a host-
// deploy inside any of the above — the child's executor is a
// NestedExecutor that wraps the parent's executor and prepends a
// "shell jump" to every primitive.
//
// Example: container-in-vm. Outer VM's executor is an SSHExecutor
// talking to the guest. The child container's executor is:
//
//    NestedExecutor{
//        Parent: outerVmSSH,
//        Jump:   NestedJump{Kind: JumpContainerExec, Engine: "podman", Target: "mychild"},
//    }
//
// When the child calls RunSystem("pacman -Sy"), NestedExecutor passes
// it to the parent as one `podman exec -i mychild sudo <shell-probe>`
// line with "pacman -Sy" fed on stdin (the probe picks the child's
// interpreter at run time — see jumpCommand). The parent's SSHExecutor
// ships that one line through ssh, and the in-guest podman lands it
// inside the child container.
//
// Composition stacks arbitrarily: container-in-vm-in-container is
// NestedExecutor{Parent: NestedExecutor{Parent: localExec, Jump: …},
// Jump: …}. Each level adds one more shell jump.
//
// A file (PutFile, GetFile) is one command of the same kind whose stdin or stdout is the file's
// content: the parent holds a private copy on its own venue and streams it through its jump, and
// the parent's executor carries that copy over the hops before it.

// JumpKind classifies how NestedExecutor enters the child environment.
// It determines the command that runs a script or carries a file across.
type JumpKind int

const (
	// JumpContainerExec enters a container with `<engine> exec -i <name>`, where
	// <engine> is NestedJump.Engine (podman / docker / containerd). The transport is
	// identical across engines — only the binary differs — so the engine is DATA
	// on the jump (NestedJump.Engine), not one enum arm per engine. This is why a
	// new engine needs no new JumpKind: it sets Engine.
	JumpContainerExec JumpKind = iota + 1

	// JumpSSH makes an additional ssh hop — used when the child
	// itself is an SSH-reachable VM inside an already-SSH-reachable
	// parent (vm-in-container, vm-in-vm).
	JumpSSH

	// JumpVirshConsole attaches to a libvirt guest's serial console
	// for emergency-only shell access (used when the guest is
	// unreachable over SSH). Best-effort; primarily a diagnostic path.
	JumpVirshConsole
)

// NestedJump describes one hop into a nested environment. The Target
// string's meaning depends on Kind:
//
//	JumpContainerExec: container name (Engine holds the CLI: podman/docker/containerd).
//	JumpSSH:           "[user@]host[:port]" or an
//	                   ssh-config alias (e.g.
//	                   "charly-<vmname>"). ssh(1) reads
//	                   ~/.ssh/config + agent for keys
//	                   and connection options — we
//	                   contain zero credential state.
//	JumpVirshConsole:  libvirt domain name.
type NestedJump struct {
	Kind   JumpKind
	Target string

	// Engine is the container-engine CLI for a JumpContainerExec hop — one of
	// the CUE-owned engine words (podman / docker / containerd). Empty defaults to
	// podman. The engine is DATA here so
	// the exec argv is built from the engine vocabulary, never an enum arm.
	Engine string

	// Namespace is the one the engine finds the container in; empty is the engine's own default.
	Namespace string

	// User is the explicit `--user` value (e.g. "1000:1000") passed to a
	// container exec hop. When set, the exec argv carries `--user <User>`
	// so the session user is deterministic instead of whatever the engine's
	// exec user/HOME resolution derives at that moment (a
	// container created during a concurrent bed window resolves uid=1000
	// gid=0 with an empty HOME even though the OCI spec carries 1000:1000
	// and HOME=/home/user). A venue that newContainerVenue makes asks the engine for
	// it; empty anywhere else means "let the engine resolve".
	User string

	// Home is the explicit HOME value (e.g. "/home/user") passed to a
	// container exec hop as `--env HOME=<Home>`. See User.
	Home string

	// Extra arguments inserted before the shell invocation. Rarely
	// needed; useful for `podman exec --env FOO=bar` or
	// `ssh -o ProxyJump=…` style tweaks.
	ExtraArgs []string
}

const nestedSSHLogLevel = "LogLevel=ERROR"

// nestedShellProbe is the interpreter invoked on the far side of a jump, for the script in the argument after it. It is
// `sh` running a bash probe rather than a bare `bash`, so the jump starts on
// every base: `sh` exists everywhere, and it hands off to bash wherever bash is
// installed. See wrapWithJump's doc comment for why a hardcoded bash breaks
// busybox bases before the script is read.
const nestedShellProbe = `sh -c 'if command -v bash >/dev/null 2>&1; then exec bash -c "$0"; else exec sh -c "$0"; fi' `

// scriptOnStdin is the script of a shell that runs what its stdin holds, and whose commands get none of it: all
// of it has been read before the first of them runs. Unlike withoutInput it adds nothing to the length of the script, which on this
// machine is part of one argument, and grows with each jump. A script that could not be read does not run, and the
// status says so.
const scriptOnStdin = `charly_script=$(cat) || exit; eval "$charly_script"`

// jumpCommand is the parent-shell command that runs command on the far side of jump, with the
// caller's stdin. command is one POSIX shell command line; asRoot puts sudo in front of it.
//
// The two transports take it at different quoting depths, and the depths are not interchangeable:
//
//   - podman/docker exec: the parent shell parses the line once and the resulting argv reaches the
//     engine verbatim, so command stands in the line as it is.
//
//   - ssh: ssh(1) joins its remote-command arguments with single spaces into one string, which the
//     remote login shell parses again. One extra quoting layer survives the parent's parse and
//     re-materializes command for the remote one; without it the probe dies on the far side with
//     `syntax error near unexpected token 'then'`.
//
// TestWrapWithJump_SurvivesTransportReparse pins both depths by running the emitted line through
// transport stubs that model each hand-off.
func jumpCommand(jump NestedJump, command string, asRoot bool) (string, error) {
	if asRoot {
		command = "sudo " + command
	}
	extras := escapeTokens(jump.ExtraArgs)
	switch jump.Kind {
	case JumpContainerExec:
		// stdin-attached, so the caller's stdin reaches the far side.
		// Layout: `<engine> exec -i [--user U] [--env HOME=H] [--env KEY=VALUE …] [extras] <target> <command>`
		engine := jump.engineCommand()
		parts := append(append(engine[:1:1], escapeTokens(engine[1:])...), "exec", "-i")
		// Deterministic session user/HOME: the engine's exec
		// user/HOME resolution can race for containers created during a
		// concurrent bed window, yielding uid=1000 gid=0 with an empty HOME
		// even though the OCI spec carries 1000:1000 + HOME=/home/user.
		// Passing the container's own configured values explicitly makes the
		// session env independent of that resolution.
		if jump.User != "" {
			parts = append(parts, "--user", deployShellQuote(jump.User))
		}
		if jump.Home != "" {
			parts = append(parts, "--env", deployShellQuote("HOME="+jump.Home))
		}
		// Session-related env vars cross the container hop so verbs that need
		// them (libvirt session-socket lookup, wayland/X11 display, dbus
		// session bus) work the same as the AI's manually-exported equivalent.
		if envFlags := buildContainerEnvFlags(); envFlags != "" {
			parts = append(parts, envFlags)
		}
		parts = append(parts, extras...)
		return strings.Join(append(parts, deployShellQuote(jump.Target), command), " "), nil

	case JumpSSH:
		destination, err := sshDestination(jump.Target)
		if err != nil {
			return "", err
		}
		// ssh(1) reads ~/.ssh/config + agent for identity and host-key
		// policy. LogLevel is fixed per call so local diagnostics cannot
		// contaminate the nested process stderr contract. The Target is either an ssh-config alias (managed
		// charly-<vmname> stanza) or "[user@]host[:port]".
		parts := append([]string{"ssh"}, escapeTokens(nestedSSHLogArgs())...)
		parts = append(append(parts, extras...), escapeTokens(destination)...)
		return strings.Join(append(parts, deployShellQuote(command)), " "), nil

	case JumpVirshConsole:
		// virsh console is interactive and does not cleanly accept
		// scripted stdin. Reject with a clear error so callers know
		// to pick JumpSSH instead. Kept as a type so future work
		// (expect-scripted console) has a placeholder.
		return "", fmt.Errorf("JumpVirshConsole does not carry a scripted command or a file — use JumpSSH or wire the guest for SSH")
	}

	return "", fmt.Errorf("NestedJump: unknown JumpKind %d", jump.Kind)
}

// defaultContainerEngine is the engine a container-exec jump uses when
// NestedJump.Engine is empty. It is an ALIAS of the one home
// (spec.DefaultContainerEngine) so the exec hop and container.EngineBinary
// resolve an unspecified engine to the SAME word.
const defaultContainerEngine = spec.DefaultContainerEngine

// engineBinary returns the container-engine CLI for a container-exec jump:
// NestedJump.Engine, defaulting to podman when unset.
func (j NestedJump) engineBinary() string {
	// Engine is an engine WORD (#EngineName), not a binary: containerd is driven
	// through nerdctl. Resolve it through the CUE-owned #EngineBinaries table so
	// the jump never invokes a non-existent `containerd exec`, without importing
	// spec/container (which imports THIS package — an import cycle). The
	// empty/unknown word resolves to the ONE default engine, preserving the
	// historical fallback.
	if binary, ok := spec.EngineBinaries[j.Engine]; ok {
		return binary
	}
	return spec.EngineBinaries[spec.DefaultContainerEngine]
}

// engineCommand is the binary, with the namespace that it works in.
func (j NestedJump) engineCommand() []string {
	if j.Namespace == "" {
		return []string{j.engineBinary()}
	}
	return []string{j.engineBinary(), "--namespace", j.Namespace}
}

// isContainerKind reports whether a JumpKind enters a container. One transport
// arm now (the engine is data), kept as a predicate so call sites read clearly.
func isContainerKind(kind JumpKind) bool {
	return kind == JumpContainerExec
}

func nestedSSHLogArgs() []string { return []string{"-o", nestedSSHLogLevel} }

// String renders a jump as a human-readable venue segment. Used as a
// component of NestedExecutor.Venue().
func (j NestedJump) String() string {
	switch j.Kind {
	case JumpContainerExec:
		return strings.Join(j.engineCommand(), " ") + "-exec:" + j.Target
	case JumpSSH:
		return "ssh:" + j.Target
	case JumpVirshConsole:
		return "virsh:" + j.Target
	}
	return "jump?"
}

// NestedExecutor wraps a parent DeployExecutor and rewrites each
// DeployExecutor primitive to run inside a nested environment via
// Jump. Stacks: a NestedExecutor can itself be the Parent of another
// NestedExecutor, yielding arbitrary-depth composition.
type NestedExecutor struct {
	Parent spec.DeployExecutor
	Jump   NestedJump

	own *atomic.Pointer[containerUser] // what the engine said of the container; nil where nobody asks it
}

// containerUser is the user of a container and its HOME, as the container is configured.
type containerUser struct{ user, home string }

// newContainerVenue is the container of jump as a venue behind parent. Its commands run as the container's own user:
// the engine is asked for it before the first of them, where the container is, and in the time of that call. A container
// that the engine does not have fails the command (D-LAW-5).
func newContainerVenue(parent spec.DeployExecutor, jump NestedJump) *NestedExecutor {
	return &NestedExecutor{Parent: parent, Jump: jump, own: new(atomic.Pointer[containerUser])}
}

// jump is n.Jump with the user of its container. A dry run asks nobody for it.
func (n *NestedExecutor) jump(ctx context.Context, dryRun bool) (NestedJump, error) {
	jump := n.Jump
	if n.own == nil || jump.User != "" || dryRun {
		return jump, nil
	}
	own := n.own.Load()
	if own == nil {
		user, home, err := containerExecUserHome(ctx, n.Parent, jump)
		if err != nil {
			return jump, err
		}
		own = &containerUser{user, home}
		n.own.Store(own)
	}
	jump.User, jump.Home = own.user, own.home
	return jump, nil
}

// Venue returns "nested:<Jump>/<parentVenue>". The parent venue is
// appended so the full chain is preserved — useful for ledger keying
// and debug output (e.g. "nested:podman-exec:mychild/ssh://arch@…").
func (n *NestedExecutor) Venue() string {
	parent := ""
	if n.Parent != nil {
		parent = n.Parent.Venue()
	}
	return "nested:" + n.Jump.String() + "/" + parent
}

// run is the shared body of RunSystem/RunUser: it wraps the script for this
// executor's jump (asRoot bakes `sudo` in front of the far-side shell probe —
// see jumpCommand), then hands the single wrapped shell line to the parent's
// RunUser — NOT RunSystem — because entering a container or ssh session already
// carries its own root-escalation semantics; we don't want a
// `sudo ssh … sudo …` triple-escalation.
func (n *NestedExecutor) run(ctx context.Context, script string, asRoot bool, opts spec.EmitOpts) error {
	if n.Parent == nil {
		return fmt.Errorf("NestedExecutor: nil Parent")
	}
	jump, err := n.jump(ctx, opts.DryRun)
	if err != nil {
		return err
	}
	wrapped, err := n.prepareJump(jump, script, asRoot)
	if err != nil {
		return err
	}
	return n.Parent.RunUser(ctx, wrapped, opts)
}

// RunSystem routes a POSIX-shell script through the jump as root. The far-side
// interpreter is bash wherever bash exists and sh on a busybox base — the script
// body must not assume bashisms (see jumpCommand / nestedShellProbe).
func (n *NestedExecutor) RunSystem(ctx context.Context, script string, opts spec.EmitOpts) error {
	return n.run(ctx, script, true /*root*/, opts)
}

// RunUser runs as the unprivileged user inside the nested
// environment.
func (n *NestedExecutor) RunUser(ctx context.Context, script string, opts spec.EmitOpts) error {
	return n.run(ctx, script, false /*root*/, opts)
}

// RunBuilder always runs on the outermost host (where podman with
// image-building capabilities lives). Delegates to the parent chain
// unchanged — nested executors never run builders inside themselves.
// Artifacts produced by the builder land on the outer host and are
// distributed to the nested environment via PutFile.
func (n *NestedExecutor) RunBuilder(ctx context.Context, opts spec.BuilderRunOpts) ([]byte, error) {
	if n.Parent == nil {
		return nil, fmt.Errorf("NestedExecutor: nil Parent")
	}
	return n.Parent.RunBuilder(ctx, opts)
}

// RunCapture executes a script inside the nested venue and returns
// stdout/stderr/exit. The parent runs the wrapped script, so multi-hop
// chains compose: harness sandbox (host) → VM (ssh) → inner-pod
// (podman exec) → nested-pod (podman exec) stacks four heredocs, and
// the output of the deepest comes back.
//
// asRoot is hard-coded to false here: test verbs probe state and add
// `sudo` explicitly when needed (matching the pre-cutover Executor.Exec
// semantics). Adding root escalation would silently change probe
// behaviour for every existing test.
func (n *NestedExecutor) RunCapture(ctx context.Context, script string) (string, string, int, error) {
	return captured(func(stdio spec.Stdio) (int, error) { return n.RunWith(ctx, script, stdio) })
}

// engineFailure is the error of a command that exited so and said this first, when its container engine failed
// instead of running it: the image's mount or its passwd file raced another build. A check must not take that for its
// verdict, so the error carries the marker that has the check run again. Only a container jump has an engine; a command
// that the container lacks is an ordinary status. See infra_classify.go.
func (n *NestedExecutor) engineFailure(exit int, said string) error {
	if !isContainerKind(n.Jump.Kind) {
		return nil
	}
	if sig, ok := ClassifyContainerInfraFailure(exit, said); ok {
		return containerInfraError(sig, exit, spec.TrimPreview(said))
	}
	return nil
}

// prepareJump wraps a script for this executor's jump.
//
// A jump INTO a guest over SSH reaches a MACHINE venue whose non-interactive shell
// never reads ~/.bashrc, so the env.d preamble is prepended BEFORE the wrap — it
// lands inside the guest, where the guest user's own env.d lives. A
// container-exec jump is NOT prefixed: its payload runs inside a container whose env
// already comes from the image's ENV directives, and the container has no candy
// env.d of its own to source.
func (n *NestedExecutor) prepareJump(jump NestedJump, script string, asRoot bool) (string, error) {
	return wrapWithJump(jump, n.withPreamble(script), asRoot)
}

// withPreamble is script as the far side of the jump runs it.
func (n *NestedExecutor) withPreamble(script string) string {
	if n.Jump.Kind == JumpSSH {
		return WithMachineVenuePreamble(script)
	}
	return script
}

// ResolveHome returns $HOME for `user` inside the leaf environment of
// this nested executor. Implementation: shell out a small `getent passwd`
// command via RunCapture (which already routes through the jump chain).
// Empty user resolves to the leaf-shell's $HOME.
func (n *NestedExecutor) ResolveHome(ctx context.Context, user string) (string, error) {
	var script string
	if user == "" {
		script = "printf %s \"$HOME\""
	} else {
		quoted := strings.ReplaceAll(user, `'`, `'\''`)
		script = "entry=$(getent passwd '" + quoted + "' 2>/dev/null) && printf %s \"$(printf %s \"$entry\" | cut -d: -f6)\""
	}
	stdout, stderr, exit, err := n.RunCapture(ctx, script)
	if err != nil {
		return "", fmt.Errorf("NestedExecutor.ResolveHome(%q): %w (stderr: %s)", user, err, strings.TrimSpace(stderr))
	}
	if exit != 0 {
		return "", fmt.Errorf("NestedExecutor.ResolveHome(%q): exit %d (stderr: %s)", user, exit, strings.TrimSpace(stderr))
	}
	home := strings.TrimSpace(stdout)
	if home == "" {
		return "", fmt.Errorf("NestedExecutor.ResolveHome(%q): empty result", user)
	}
	return home, nil
}

// Kind reports the venue's coarse classification, derived from the
// LEAF jump (this NestedExecutor's own Jump). The parent chain doesn't
// affect Kind because tests care about what their probe lands in, not
// the path taken to reach it.
func (n *NestedExecutor) Kind() string {
	switch n.Jump.Kind {
	case JumpContainerExec:
		return "container"
	case JumpSSH, JumpVirshConsole:
		return "vm"
	}
	return "unknown"
}

// PutFile places a file on the nested venue. The parent holds a copy only its own user can read,
// under a name no other call uses, and streams it through the jump. The script on the far side makes
// the folder, writes a temporary file beside the target and moves it into place, so a reader sees the
// old content or the new one. Its exit status is the result.
func (n *NestedExecutor) PutFile(ctx context.Context, localPath, remotePath string, mode uint32, ownerRoot bool, opts spec.EmitOpts) error {
	if n.Parent == nil {
		return fmt.Errorf("NestedExecutor: nil Parent")
	}
	target := deployShellQuote(remotePath)
	cmd, err := n.fileCommand(ctx, `set -e
if [ -d `+target+` ]; then echo "the target is a directory" >&2; exit 1; fi
dir=`+deployShellQuote(path.Dir(remotePath))+`
mkdir -p "$dir"
umask 077
tmp=$(mktemp "$dir/.charly.XXXXXX")
trap 'rm -f "$tmp"' EXIT
cat > "$tmp"
chmod `+permOctal(mode)+` "$tmp"
mv -f "$tmp" `+target, ownerRoot, opts)
	if err != nil {
		return err
	}
	stage := stagePath()
	if err := n.Parent.PutFile(ctx, localPath, stage, 0o600, false, opts); err != nil {
		return fmt.Errorf("staging %s on parent: %w", localPath, err)
	}
	if err := n.Parent.RunUser(ctx, "trap 'rm -f "+stage+"' EXIT\n"+cmd+" < "+stage+"\n", opts); err != nil {
		return fmt.Errorf("placing %s on %s: %w", remotePath, n.Venue(), err)
	}
	return nil
}

// GetFile reads a file of the nested venue. The jump runs only `cat`, and the parent's shell
// redirects it into a copy only its own user can read, under a name no other call uses, which
// Parent.GetFile then reads. The redirect is byte-level, so binary content survives.
func (n *NestedExecutor) GetFile(ctx context.Context, remotePath string, asRoot bool, opts spec.EmitOpts) (content []byte, err error) {
	if n.Parent == nil {
		return nil, fmt.Errorf("NestedExecutor: nil Parent")
	}
	cmd, err := n.fileCommand(ctx, "cat "+deployShellQuote(remotePath), asRoot, opts)
	if err != nil {
		return nil, err
	}
	stage := stagePath()
	defer func() { err = errors.Join(err, n.Parent.RunUser(ctx, "rm -f "+stage, opts)) }()
	if err := n.Parent.RunUser(ctx, "umask 077\n"+cmd+" < /dev/null > "+stage+"\n", opts); err != nil {
		return nil, fmt.Errorf("reading %s on %s: %w", remotePath, n.Venue(), err)
	}
	return n.Parent.GetFile(ctx, stage, false, opts)
}

// fileCommand is the parent-shell command that runs a file script on the far side with the caller's
// stdin. A container's engine enters as root itself, so the image needs no sudo.
func (n *NestedExecutor) fileCommand(ctx context.Context, script string, asRoot bool, opts spec.EmitOpts) (string, error) {
	jump := n.Jump
	if asRoot && isContainerKind(jump.Kind) {
		jump.User, jump.Home, asRoot = "0", "", false
	} else {
		var err error
		if jump, err = n.jump(ctx, opts.DryRun); err != nil {
			return "", err
		}
	}
	return jumpCommand(jump, "sh -c "+deployShellQuote(script), asRoot)
}

// stagePath is a new path for a file on its way through a venue. Its name is random, so calls that
// carry files of one name never share it, and it needs no quoting.
func stagePath() string { return "/tmp/charly-stage-" + rand.Text() }

// wrapWithJump rewrites a script so it executes inside the nested
// environment when run by the parent executor. The return value is a
// single command line for the PARENT's shell, which internally invokes the
// child shell with the script fed via stdin.
//
// That line must be POSIX sh, not bash: the parent is bash only when it is a
// ShellExecutor or SSHExecutor. When the parent is itself a NestedExecutor,
// the parent's shell is whatever nestedShellProbe selected one level up — `sh`
// on a busybox intermediate — so a bashism in the emitted line would break the
// hop above this one. Everything emitted here (heredocs, `{ … } >`, quoting) is
// POSIX-portable for that reason.
//
// Heredoc-delim uniqueness across nesting depths: the delim is
// derived by counting how many `CHARLY_NESTED_SCRIPT_EOF` tokens already
// appear in the inner script. A 3-deep chain stacks three heredocs,
// each needing a DIFFERENT terminator — otherwise the OUTERMOST shell
// terminates its heredoc on the first occurrence (the innermost
// open) and the trailing closing delims are interpreted as
// commands. The count-and-suffix approach guarantees each level uses
// a delim absent from its inner content.
//
// Env-var propagation across container hops: when the jump kind is
// JumpContainerExec, a curated allowlist of session-
// related env vars (XDG_RUNTIME_DIR, DISPLAY, WAYLAND_DISPLAY,
// DBUS_SESSION_BUS_ADDRESS) is propagated via `--env KEY=VALUE` flags
// when set in the parent's environ. This is critical for libvirt
// session-socket lookup (libvirt: verbs find their socket at
// $XDG_RUNTIME_DIR/libvirt/libvirt-sock) and for any Wayland/X11
// verb that consults DISPLAY / WAYLAND_DISPLAY.
//
// Shell selection across bases: the nested shell is chosen AT RUN TIME inside
// the target rather than hardcoded to bash, because busybox bases ship no
// bash at all — `podman exec <busybox-base> bash` fails before the script is
// ever read, with the OCI runtime's "attempted to invoke a command that was
// not found" (exit 127), which reads as an infra failure rather than a missing
// interpreter. `sh` is the one interpreter guaranteed present on every base, so
// it runs the probe and `exec`s bash when bash exists — a bash-bearing base is
// therefore unaffected (it still gets real bash — verified on a Fedora image by
// reading `$0`, which reports `bash` on the hand-off and `sh` on the fallback;
// NOT $BASH_VERSION, which bash exports even when invoked as sh and so cannot
// witness the branch), while a busybox base degrades to sh instead of failing to
// start. The `exec` replaces the probe shell so no extra
// process sits between the jump and the script.
//
// The probe is emitted at a DIFFERENT quoting depth per jump kind, because the
// container engines deliver real argv while ssh(1) joins its remote-command
// arguments into one string that the remote login shell re-parses. jumpCommand owns
// that asymmetry and documents why it cannot be collapsed.
func wrapWithJump(jump NestedJump, script string, asRoot bool) (string, error) {
	cmd, err := jumpCommand(jump, nestedShellProbe+deployShellQuote(scriptOnStdin), asRoot)
	if err != nil {
		return "", err
	}

	// Choose a heredoc delimiter that does NOT already appear in the
	// inner script. For a non-nested call (script has zero inner
	// delims), use the bare base name. For a wrapping call (inner
	// already contains N copies of the base, from prior wrapWithJump
	// invocations at deeper levels), append a counter suffix so the
	// outer's open+close pair is distinct from every inner pair.
	baseDelim := "CHARLY_NESTED_SCRIPT_EOF"
	delim := baseDelim
	if n := strings.Count(script, baseDelim); n > 0 {
		delim = fmt.Sprintf("%s_%d", baseDelim, n)
	}
	return fmt.Sprintf("%s <<'%s'\n%s\n%s\n", cmd, delim, script, delim), nil
}

// sshDestination are the arguments that name the target of an ssh jump: ssh takes its port apart from the host.
func sshDestination(target string) ([]string, error) {
	user, host, port := parseSSHTarget(target)
	if host == "" {
		return nil, fmt.Errorf("NestedJump{JumpSSH}: target %q missing host", target)
	}
	if user != "" {
		host = user + "@" + host
	}
	if port > 0 {
		return []string{"-p", strconv.Itoa(port), host}, nil
	}
	return []string{host}, nil
}

// parseSSHTarget splits a "user@host:port" target string into its
// components. Missing user is "", missing port is 0.
func parseSSHTarget(target string) (user, host string, port int) {
	rest := target
	if u, r, ok := strings.Cut(rest, "@"); ok {
		user, rest = u, r
	}
	if idx := strings.LastIndex(rest, ":"); idx >= 0 {
		host = rest[:idx]
		if p, err := parsePositiveInt(rest[idx+1:]); err == nil {
			port = p
		}
	} else {
		host = rest
	}
	return user, host, port
}

// parsePositiveInt parses a non-empty positive decimal integer from s.
// Used for port numbers in parseSSHTarget.
func parsePositiveInt(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty integer")
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("non-digit in %q", s)
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

// containerEnvPropagationKeys is the curated allowlist of environment
// variables that wrapWithJump propagates across container hops via
// `--env KEY=VALUE` flags. The list is small + load-bearing:
//
//   - XDG_RUNTIME_DIR: libvirt session-socket lookup
//     ($XDG_RUNTIME_DIR/libvirt/libvirt-sock). Without this, every
//     `charly check libvirt …` invocation inside a nested container fails
//     with "Cannot connect to socket" because the in-container
//     default ($XDG_RUNTIME_DIR=/run/user/1000) doesn't match the
//     host's pinned location ($HOME/.local/share/charly-runtime).
//   - DISPLAY: X11 / XWayland display selection.
//   - WAYLAND_DISPLAY: wayland compositor socket selection.
//   - DBUS_SESSION_BUS_ADDRESS: per-user dbus session bus path.
//
// Only NON-EMPTY values are propagated — an unset env in the parent
// stays unset in the child, preserving the existing in-container
// defaults for verbs that don't need the parent's session.
//
// A value that references the host's per-user session runtime dir
// (/run/user/<uid>) is ALSO skipped (see referencesHostSessionRuntimeDir):
// that path is created by the host login session and does not exist in a
// rootless pod, so forcing it breaks podman/buildah/rootless-libvirt. The
// libvirt-socket case above is unaffected — it pins XDG_RUNTIME_DIR to
// $HOME/.local/share/charly-runtime, which is not under /run/user/<uid>.
//
// The allowlist is deliberately narrow. New entries should require
// explicit justification (a verb that needs them, an actual
// reproducible bug from a canary).
var containerEnvPropagationKeys = []string{
	"XDG_RUNTIME_DIR",
	"DISPLAY",
	"WAYLAND_DISPLAY",
	"DBUS_SESSION_BUS_ADDRESS",
}

// hostSessionRuntimeDirPattern matches a reference to the host's per-user XDG
// session runtime directory, `/run/user/<numeric-uid>`. It matches both the
// bare directory (XDG_RUNTIME_DIR=/run/user/1000) and embedded forms
// (DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus).
var hostSessionRuntimeDirPattern = regexp.MustCompile(`/run/user/[0-9]+`)

// referencesHostSessionRuntimeDir reports whether a session-env value points at
// the host's per-user session runtime directory. Such a value must NEVER be
// forced into a target container: `/run/user/<uid>` is created by the host's
// login session (logind/pam_systemd) and does not exist inside a rootless pod,
// which bakes its OWN XDG_RUNTIME_DIR (desktop images use /tmp). Forcing the
// host path makes podman / buildah / rootless-libvirt `lstat` a non-existent
// directory and fail ("lstat /run/user/1000: no such file or directory" /
// "Cannot create user runtime directory '/run/user/1000/libvirt'"). Only an
// explicitly-pinned, bind-mounted runtime location (the libvirt-socket case in
// containerEnvPropagationKeys uses $HOME/.local/share/charly-runtime, NOT
// /run/user/<uid>) is safe to cross the container boundary.
func referencesHostSessionRuntimeDir(v string) bool {
	return hostSessionRuntimeDirPattern.MatchString(v)
}

// buildContainerEnvFlags returns a space-separated string of `--env
// KEY=VALUE` flags for the curated allowlist, suitable for inlining
// into a `<engine> exec ...` command. Returns "" when none of the
// allowlisted vars are set in the parent environ — the caller then
// emits a no-flags exec line, matching the pre-2026-04-27 behaviour
// when no propagation is needed. Values that reference the host's
// per-user session runtime dir (/run/user/<uid>) are skipped — see
// referencesHostSessionRuntimeDir — so the container's own baked
// XDG_RUNTIME_DIR (e.g. /tmp) stands and nested rootless podman /
// buildah / libvirt-session keep working.
func buildContainerEnvFlags() string {
	var flags []string
	for _, key := range containerEnvPropagationKeys {
		val := os.Getenv(key)
		if val == "" {
			continue
		}
		if referencesHostSessionRuntimeDir(val) {
			continue
		}
		flags = append(flags, "--env", deployShellQuote(key+"="+val))
	}
	return strings.Join(flags, " ")
}

// containerExecUserHome inspects a RUNNING container's OCI spec for the
// configured User and HOME env, returning them as the explicit `--user` and
// `--env HOME=` values an exec hop should pass. Returns ("", "") when it
// carries neither. The engine is asked at parent, and for a container only: an
// image may have the same name.
//
// The values come from the container's own runtime config (.Config.User /
// .Config.Env), which is authoritative: the exec-resolution race
// breaks the DERIVED session env (uid=1000 gid=0, empty HOME) for containers
// created during a concurrent bed window, NOT the spec. Reading the spec and
// passing it back explicitly makes the session env deterministic.
func containerExecUserHome(ctx context.Context, parent spec.DeployExecutor, jump NestedJump) (user, home string, err error) {
	argv := append(jump.engineCommand(), "inspect", "--type", "container", "--format", "{{.Config.User}}|{{range .Config.Env}}{{.}}\n{{end}}", jump.Target)
	out, says, exit, err := parent.RunCapture(ctx, strings.Join(escapeTokens(argv), " "))
	if err == nil && exit != 0 {
		signature, known := ClassifyContainerInfraFailure(exit, says)
		if !known {
			signature = "the engine does not answer for it"
		}
		err = containerInfraError(signature, exit, spec.TrimPreview(says))
	}
	if err != nil {
		return "", "", fmt.Errorf("ask %s for the container %s: %w", argv[0], jump.Target, err)
	}
	user, home = parseContainerUserHome(out)
	return user, home, nil
}

// parseContainerUserHome extracts the User and HOME from the inspect output
// layout `<user>|<env1>\n<env2>\n…` — the user is before the first `|`, each
// env pair is on its own line. Returns ("", "") when the user is empty.
func parseContainerUserHome(out string) (user, home string) {
	user, envBlock, _ := strings.Cut(out, "|")
	user = strings.TrimSpace(user)
	if user == "" {
		return "", ""
	}
	for _, line := range strings.Split(envBlock, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && k == "HOME" {
			return user, v
		}
	}
	return user, ""
}

// escapeTokens wraps each token in single quotes for safe embedding in a
// POSIX shell line. Not "a bash line": its only caller is wrapWithJump, whose
// emitted line runs in the PARENT's shell — which is `sh` when the parent is
// itself a NestedExecutor over a busybox intermediate. Single-quoting is POSIX,
// so the transform is correct either way; the sibling quoter is
// deployShellQuote. Empty input returns a nil slice so strings.Join yields
// "" rather than " ".
func escapeTokens(tokens []string) []string {
	if len(tokens) == 0 {
		return nil
	}
	out := make([]string, len(tokens))
	for i, t := range tokens {
		out[i] = deployShellQuote(t)
	}
	return out
}

// Suppress "unused" complaints for stdlib packages referenced only in
// doc comments — the compile would reject a truly unused import,
// while these helpers use exec / os / bytes variants across branches.
// (Kept as an explicit reminder for code readers. Go's compiler
// enforces the rule for production imports.)
var _ = exec.Command
var _ = os.Stderr
var _ = bytes.NewReader

// NestedContainerName maps a dotted deploy path (e.g. "stack.web") to the
// container/venue name form ("stack_web") used for nested-executor addressing.
func NestedContainerName(path string) string {
	return strings.ReplaceAll(path, ".", "_")
}

// exec user/HOME: see deploy_executor_nested.go
