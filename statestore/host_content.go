package statestore

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/opencharly/spec/climodel"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

// ContentBackend is the host's immutable content-addressed byte store. ReadBlob
// verifies bytes against the digest and wraps fs.ErrNotExist for a missing blob.
type ContentBackend interface {
	PutBlob([]byte) (string, error)
	ReadBlob(string) ([]byte, error)
}

// ErrContentUnavailable classifies a content backend that could not open its store.
var ErrContentUnavailable = errors.New("image content store unavailable")

func contentBackendError(err error, operation string) error {
	if !errors.Is(err, ErrContentUnavailable) {
		return status.Error(codes.Internal, operation)
	}
	st := status.New(codes.Unavailable, ErrContentUnavailable.Error())
	// A non-OK gRPC status does not carry a unary response body. Carry the
	// same #Error object in its status details; only safe fixed text is used.
	detail := &structpb.Struct{Fields: map[string]*structpb.Value{
		"code":    structpb.NewStringValue("unavailable"),
		"message": structpb.NewStringValue(st.Message()),
	}}
	withDetail, detailErr := st.WithDetails(detail)
	if detailErr != nil {
		return status.Error(codes.Internal, "encode content store error")
	}
	return withDetail.Err()
}

// WithContent returns a store with the host's existing content store attached.
// It does not publish or retain an OCI image entry.
func (s *Store) WithContent(backend ContentBackend) *Store {
	next := *s
	next.content = backend
	return &next
}

// A content envelope is checked before Go decoding can drop empty/null arms.
func contentEnvelope(payload []byte) map[string]any {
	var arms map[string]any
	if json.Unmarshal(payload, &arms) != nil {
		return nil
	}
	if _, present := arms["content"]; !present {
		return nil
	}
	return arms
}

func (s *Store) getContent(arms map[string]any) (*pb.GetOutput, error) {
	key, present := arms["content"].(string)
	if err := climodel.ValidateGenerated("#StoreKey", arms); err != nil || !present {
		return nil, status.Error(codes.InvalidArgument, "invalid content key")
	}
	if s.content == nil {
		return nil, status.Errorf(codes.Unimplemented, "the content store row is not served by this host (%s)", unservedRows)
	}
	data, err := s.content.ReadBlob(key)
	if errors.Is(err, fs.ErrNotExist) && !errors.Is(err, ErrContentUnavailable) {
		return nil, status.Error(codes.NotFound, "content digest not found")
	}
	if err != nil {
		return nil, contentBackendError(err, "read immutable content")
	}
	value := spec.Base64(base64.StdEncoding.EncodeToString(data))
	out, err := json.Marshal(spec.StoreValueWire{Content: &value})
	if err != nil {
		return nil, status.Error(codes.Internal, "encode immutable content")
	}
	return &pb.GetOutput{Get: out}, nil
}

func (s *Store) putContent(arms map[string]any) (*pb.PutOutput, error) {
	value, present := arms["content"].(string)
	if err := climodel.ValidateGenerated("#PutInput", arms); err != nil || !present {
		return nil, status.Error(codes.InvalidArgument, "invalid content input")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "content is not canonical base64")
	}
	if s.content == nil {
		return nil, status.Errorf(codes.Unimplemented, "the content store row is not served by this host (%s)", unservedRows)
	}
	digest, err := s.content.PutBlob(data)
	if err != nil {
		return nil, contentBackendError(err, "write immutable content")
	}
	out, err := json.Marshal(spec.PutOutput{Digest: spec.Digest(digest)})
	if err != nil {
		return nil, status.Error(codes.Internal, "encode content digest")
	}
	return &pb.PutOutput{Put: out}, nil
}
