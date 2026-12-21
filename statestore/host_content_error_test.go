package statestore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"strings"
	"testing"

	pb "github.com/opencharly/spec/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/structpb"
)

type faultContent struct{ err error }

func (b faultContent) PutBlob([]byte) (string, error)  { return "", b.err }
func (b faultContent) ReadBlob(string) ([]byte, error) { return nil, b.err }

type contentWireServer struct {
	pb.UnimplementedCharlyServer
	store *Store
}

func (s contentWireServer) Get(_ context.Context, in *pb.GetInput) (*pb.GetOutput, error) {
	return s.store.ServeGet(nil, in)
}
func (s contentWireServer) Put(_ context.Context, in *pb.PutInput) (*pb.PutOutput, error) {
	return s.store.ServePut(nil, in)
}

func TestContentUnavailableWire(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The marker is deliberately not a public message. The backend may wrap it
	// with sensitive diagnostics and errors.Is must still recognize it.
	host := store.WithContent(faultContent{fmt.Errorf("private-root: %w", errors.Join(ErrContentUnavailable, fs.ErrNotExist))})
	lis := bufconn.Listen(1 << 16)
	srv := grpc.NewServer()
	pb.RegisterCharlyServer(srv, contentWireServer{store: host})
	done := make(chan struct{})
	go func() { defer close(done); _ = srv.Serve(lis) }()
	t.Cleanup(func() { srv.Stop(); _ = lis.Close(); <-done })
	conn, err := grpc.NewClient("passthrough:///content-fixture", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	c := pb.NewCharlyClient(conn)
	// The calls are bounded by the test binary's own timeout: a fixed window here would judge the
	// host's load, not the reply.
	ctx := t.Context()
	_, putErr := c.Put(ctx, &pb.PutInput{Put: []byte(`{"content":"AA=="}`)})
	_, getErr := c.Get(ctx, &pb.GetInput{Get: []byte(`{"content":"sha256:` + strings.Repeat("a", 64) + `"}`)})
	for _, e := range []error{putErr, getErr} {
		s := status.Convert(e)
		if s.Code() != codes.Unavailable || s.Message() != "image content store unavailable" {
			t.Errorf("status: %v", e)
			continue
		}
		var matched bool
		for _, d := range s.Details() {
			if detail, ok := d.(*structpb.Struct); ok && detail.Fields["code"].GetStringValue() == "unavailable" && detail.Fields["message"].GetStringValue() == s.Message() {
				matched = true
			}
		}
		if !matched || strings.Contains(fmt.Sprint(s.Proto()), "private-root") {
			t.Errorf("safe #Error detail absent or leaked")
		}
	}
	if _, e := c.Put(ctx, &pb.PutInput{Put: []byte(`{"content":null}`)}); status.Code(e) != codes.InvalidArgument {
		t.Errorf("malformed put: %v", e)
	}
	if _, e := c.Get(ctx, &pb.GetInput{Get: []byte(`{"content":"not-a-digest"}`)}); status.Code(e) != codes.InvalidArgument {
		t.Errorf("malformed get: %v", e)
	}
	miss := store.WithContent(faultContent{fs.ErrNotExist})
	if _, e := miss.ServeGet(nil, &pb.GetInput{Get: []byte(`{"content":"sha256:` + strings.Repeat("a", 64) + `"}`)}); status.Code(e) != codes.NotFound {
		t.Errorf("missing digest: %v", e)
	}
	untyped := store.WithContent(faultContent{status.Error(codes.Unavailable, "private-root")})
	if _, e := untyped.ServePut(nil, &pb.PutInput{Put: []byte(`{"content":"AA=="}`)}); status.Code(e) != codes.Internal || strings.Contains(e.Error(), "private-root") {
		t.Errorf("unclassified backend error: %v", e)
	}
}
