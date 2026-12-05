package proc

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/opencharly/spec/proc/reexectest"
)

// A process that never registered as the charly CLI — this test binary — runs no charly child
// of itself: executing it would re-run the suite, which reaches the same call and recurses.
func TestRunCharlySubcommandCtx_UnregisteredSpawnsNothing(t *testing.T) {
	read := reexectest.Log(t)
	err := RunCharlySubcommandCtx(context.Background(), "config", "probe")
	if got := read(); got != "" {
		t.Fatalf("the unregistered test binary was executed as charly with %q", got)
	}
	if err == nil || !strings.Contains(err.Error(), "not a registered charly CLI") {
		t.Fatalf("err = %v, want the not-registered refusal", err)
	}
	if _, _, err := CharlyCLI(); err == nil {
		t.Fatal("CharlyCLI answered for an unregistered process")
	}
}

// A registered charly CLI names itself and its build, and runs its subcommands as children of
// its own executable.
func TestRunCharlySubcommandCtx_RegisteredRunsItself(t *testing.T) {
	read := reexectest.Log(t)
	t.Cleanup(RegisterCharlyCLI(" 2026.339.0900\n"))
	exe, version, err := CharlyCLI()
	self, _ := os.Executable()
	if err != nil || exe != self || version != "2026.339.0900" {
		t.Fatalf("CharlyCLI() = (%q, %q, %v), want (%q, \"2026.339.0900\", nil)", exe, version, err, self)
	}
	_ = RunCharlySubcommandCtx(context.Background(), "config", "probe")
	if got := read(); got != "config probe" {
		t.Fatalf("registered child args = %q, want \"config probe\"", got)
	}
}
