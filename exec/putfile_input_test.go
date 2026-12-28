package exec

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pb "github.com/opencharly/spec/proto"
)

// TestPutFileSendsTheContentAsTheCommandsInput (D-PROTO-10, D-SEC-1): a file larger than one argument may hold is
// written whole, and the content is the command's input and never an argument, which every user of the venue reads.
func TestPutFileSendsTheContentAsTheCommandsInput(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name    string
		content []byte
	}{
		{"empty", nil},
		{"small", []byte("a secret\n")},
		{"200 KiB", bytes.Repeat([]byte("0123456789abcdef"), 200*64)},
	} {
		path := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "_"))
		if err := shellExecutor(t).PutFile(within(t), path, c.content, 0o600, false); err != nil {
			t.Errorf("%s: PutFile: %v", c.name, err)
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil || sha256.Sum256(got) != sha256.Sum256(c.content) {
			t.Errorf("%s: the file has %d bytes, %v; want %d", c.name, len(got), err, len(c.content))
		}
	}

	secret := []byte("a secret no argument may carry")
	client := &venueClient{venue: []*pb.TerminalFrame{exitFrame(0)}, waitClose: true}
	if err := NewInProcExecutor(client, "web").PutFile(t.Context(), "/etc/x", secret, 0o600, false); err != nil {
		t.Fatal(err)
	}
	script, _ := inputOf(t, client.sent)["command"].([]any)
	if line := script[2].(string); strings.Contains(line, base64.StdEncoding.EncodeToString(secret)) || strings.Contains(line, string(secret)) {
		t.Errorf("the command line carries the content: %s", line)
	}
	if got := stdinOf(t, client.sent); !bytes.Equal(got, secret) {
		t.Errorf("the input sent is %q, want the content", got)
	}
}
