package hostenv

import (
	"slices"
	"testing"
)

// TestTheOtherMachineGetsTheCommandAsItWasTyped — only the options that say which machine it is, and how to reach
// it, stay on this one. `-C` names the directory the command runs in, on whichever machine runs it (D-PROTO-16).
func TestTheOtherMachineGetsTheCommandAsItWasTyped(t *testing.T) {
	for name, c := range map[string]struct{ typed, sent []string }{
		"no option":                  {[]string{"box", "list"}, []string{"box", "list"}},
		"host options":               {[]string{"--host", "o", "--host-identity-file", "id", "--host-option", "Port=2222", "status"}, []string{"status"}},
		"host options with a =":      {[]string{"--host=o", "--host-identity-file=id", "--host-option=Port=2222", "status"}, []string{"status"}},
		"a directory":                {[]string{"--host", "o", "-C", "/srv/demo", "box", "validate"}, []string{"-C", "/srv/demo", "box", "validate"}},
		"a directory in one word":    {[]string{"-C/srv/demo", "--host=o", "box", "validate"}, []string{"-C/srv/demo", "box", "validate"}},
		"an argument of the command": {[]string{"--host", "o", "shell", "web", "--", "tar", "-C", "/tmp", "--host", "x"}, []string{"shell", "web", "--", "tar", "-C", "/tmp", "--host", "x"}},
	} {
		if got := buildRemoteArgv(c.typed); !slices.Equal(got, c.sent) {
			t.Errorf("%s: %q is sent as %q, want %q", name, c.typed, got, c.sent)
		}
	}
}
