package callerror_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/spec"
)

// failing answers every `check` with err.
type failing struct {
	pb.UnimplementedCharlyServer
	err error
}

func (f failing) Check(context.Context, *pb.CheckInput) (*pb.CheckOutput, error) {
	return nil, callerror.Answer(f.err)
}

// received is the error a client of the wire gets for err.
func received(t *testing.T, err error) error {
	t.Helper()
	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	pb.RegisterCharlyServer(server, failing{err: err})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, dialErr := grpc.NewClient("passthrough:///plugin",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if dialErr != nil {
		t.Fatal(dialErr)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_, callErr := pb.NewCharlyClient(conn).Check(t.Context(), &pb.CheckInput{})
	return callErr
}

// TestACallFailsWithItsError: a failed call ends with the status of its code and the whole #Error, also when a caller
// that got it passes it on with words of its own (D-PROTO-7).
func TestACallFailsWithItsError(t *testing.T) {
	whole := &callerror.Error{Said: spec.Error{
		Code: "conflict", Message: "two owners", Identity: "web.db", Position: &spec.Position{File: "charly.yml", Line: 7},
		Diagnostic: []spec.Diagnostic{{Severity: "error", Message: "is no user"}},
	}}
	for name, c := range map[string]struct {
		fail error
		code codes.Code
		want spec.Error
	}{
		"an #Error":        {whole, codes.Aborted, whole.Said},
		"one passed on":    {fmt.Errorf("resolve kind:pod: %w", callerror.Received(whole, nil)), codes.Aborted, whole.Said},
		"a status alone":   {status.Error(codes.NotFound, "no digest"), codes.NotFound, spec.Error{Code: "not_found", Message: "no digest"}},
		"any other error":  {errors.New("disk full"), codes.Internal, spec.Error{Code: "internal", Message: "disk full"}},
		"a cancelled call": {fmt.Errorf("copy: %w", context.Canceled), codes.Canceled, spec.Error{Code: "cancelled", Message: "copy: context canceled"}},
		"a late call":      {context.DeadlineExceeded, codes.DeadlineExceeded, spec.Error{Code: "deadline", Message: "context deadline exceeded"}},
	} {
		err := received(t, c.fail)
		var got *callerror.Error
		if status.Code(err) != c.code || !errors.As(callerror.Received(err, nil), &got) || !reflect.DeepEqual(got.Said, c.want) {
			t.Errorf("%s: status %s, %+v; want %s, %+v", name, status.Code(err), got, c.code, c.want)
		}
	}
	if err := errors.Join(callerror.Answer(nil), callerror.Received(nil, nil)); err != nil {
		t.Errorf("no error became %v", err)
	}
}

// TestAnErrorInTheReplyIsRead: an existing plugin answers with the status OK and its #Error in the reply.
func TestAnErrorInTheReplyIsRead(t *testing.T) {
	for reply, want := range map[string]spec.Error{
		`{"code":"conflict","message":"no check","identity":"web"}`: {Code: "conflict", Message: "no check", Identity: "web"},
		`{"message":"no code"}`: {Code: "internal"},
	} {
		var got *callerror.Error
		if !errors.As(callerror.Received(nil, []byte(reply)), &got) || got.Said.Code != want.Code || want.Message != "" && !reflect.DeepEqual(got.Said, want) {
			t.Errorf("%s: %+v, want %+v", reply, got, want)
		}
	}
}

// TestEveryCodeHasAStatusOfItsOwn takes the codes from the schema, so a word added there needs its status here.
func TestEveryCodeHasAStatusOfItsOwn(t *testing.T) {
	source, err := schema.FS.ReadFile("error.cue")
	if err != nil {
		t.Fatal(err)
	}
	table := regexp.MustCompile(`(?m)^_errorCode: +\{(.*)\}`).FindSubmatch(source)
	if table == nil {
		t.Fatal("error.cue has no _errorCode")
	}
	words := map[codes.Code]string{}
	for _, word := range regexp.MustCompile(`(\w+): \{\}`).FindAllSubmatch(table[1], -1) {
		code := status.Code(callerror.Errorf(string(word[1]), "m"))
		if other := words[code]; other != "" || code == codes.OK || code == codes.Unknown {
			t.Errorf("%s has the status %s, which %q has too or which is none", word[1], code, other)
		}
		words[code] = string(word[1])
	}
	if len(words) < 2 {
		t.Fatalf("read only %q of _errorCode", slices.Collect(maps.Values(words)))
	}
}

// TestTheTextOfAnError names the place, the node and each diagnostic.
func TestTheTextOfAnError(t *testing.T) {
	err := &callerror.Error{Said: spec.Error{
		Code: "invalid", Message: "two owners", Identity: "web.db", Position: &spec.Position{File: "charly.yml", Line: 7},
		Diagnostic: []spec.Diagnostic{{Message: "is no user", Path: "file.0.owner"}, {Message: "see the os"}},
	}}
	if want := "charly.yml:7: web.db: invalid: two owners\n  file.0.owner: is no user\n  see the os"; err.Error() != want {
		t.Errorf("got  %s\nwant %s", err, want)
	}
}

// TestAnUnknownCodeKeepsTheMessage: an error whose code is no word of `_errorCode` still ends its call as an error, and says
// what it said (D-PROTO-7).
func TestAnUnknownCodeKeepsTheMessage(t *testing.T) {
	got := callerror.Received(callerror.Answer(callerror.Errorf("denied", "no node is named %q", "web")), nil)
	if got == nil || !strings.HasPrefix(got.Error(), "internal: ") || !strings.Contains(got.Error(), `no node is named "web"`) || !strings.Contains(got.Error(), "denied") {
		t.Errorf("received %v", got)
	}
}
