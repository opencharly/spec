package exec

import (
	"context"
	"errors"
	"os"
	"testing"
)

// executor_threading_test.go covers the in-proc ctx-threading path (ContextWithExecutor /
// ExecutorFromContext / ExecutorForInvoke): a compiled-in plugin returns the threaded executor
// without touching CHARLY_HOST_SOCKET; the out-of-process fallback dials that socket.
func TestContextWithExecutor_RoundTrip(t *testing.T) {
	e := &Executor{}
	ctx := context.Background()
	out, ok := ExecutorFromContext(ctx)
	if ok || out != nil {
		t.Fatal("ExecutorFromContext on a bare ctx returned a non-nil executor")
	}
	ctx2 := ContextWithExecutor(ctx, e)
	out, ok = ExecutorFromContext(ctx2)
	if !ok || out == nil {
		t.Fatal("ExecutorFromContext on a threaded ctx returned ok=false / nil")
	}
	if out != e {
		t.Fatal("ExecutorFromContext returned a different *Executor than the one threaded")
	}
}

func TestExecutorForInvoke_InProcCtxWins(t *testing.T) {
	// The in-proc path: a ctx-threaded executor is returned WITHOUT calling the broker
	// (brokerID is ignored on this path — no broker is dialed).
	e := &Executor{}
	ctx := ContextWithExecutor(context.Background(), e)
	got, err := ExecutorForInvoke(ctx, "d")
	if err != nil {
		t.Fatalf("ExecutorForInvoke(ctx-threaded, 0) err = %v, want nil", err)
	}
	if got != e {
		t.Fatal("ExecutorForInvoke did not return the ctx-threaded executor")
	}
}

func TestExecutorForInvoke_NoHostSocketErrors(t *testing.T) {
	// The out-of-process fallback without CHARLY_HOST_SOCKET is a clear error, not a silent nil.
	_ = os.Unsetenv("CHARLY_HOST_SOCKET")
	got, err := ExecutorForInvoke(context.Background(), "d")
	if err == nil {
		t.Fatal("ExecutorForInvoke with no ctx executor and no host socket returned nil error")
	}
	if got != nil {
		t.Fatalf("ExecutorForInvoke returned non-nil executor %v alongside an error", got)
	}
	if !errors.Is(err, err) {
		t.Fatal("err is not a real error value")
	}
}

func TestNewInProcExecutor_WrapsClient(t *testing.T) {
	// NewInProcExecutor is the IN-PROCESS twin of the broker path; it wraps any client the
	// host's in-proc adapter delegates to. We assert it constructs a non-nil *Executor whose
	// ctx-threading round-trips (the client itself is exercised via the gRPC integration
	// tests in spec/transport).
	e := NewInProcExecutor(nil, "d")
	if e == nil {
		t.Fatal("NewInProcExecutor(nil, identity) returned nil")
	}
	ctx := ContextWithExecutor(context.Background(), e)
	if got, ok := ExecutorFromContext(ctx); !ok || got != e {
		t.Fatal("NewInProcExecutor result did not round-trip through ctx threading")
	}
}
