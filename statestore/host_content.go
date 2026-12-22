package statestore

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/climodel"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// ContentBackend is the host's immutable content-addressed byte store. ReadBlob
// verifies bytes against the digest and wraps fs.ErrNotExist for a missing blob.
type ContentBackend interface {
	PutBlob([]byte) (string, error)
	ReadBlob(string) ([]byte, error)
}

// ErrContentUnavailable classifies a content backend that could not open its store.
var ErrContentUnavailable = errors.New("image content store unavailable")

// contentBackendError is safe to answer: it holds no text of the backend, which may name a path of the host.
func contentBackendError(err error, operation string) error {
	if errors.Is(err, ErrContentUnavailable) {
		return callerror.Errorf("unavailable", "%s", ErrContentUnavailable)
	}
	return callerror.Errorf("internal", "%s", operation)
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
		return nil, callerror.Errorf("invalid", "invalid content key")
	}
	if s.content == nil {
		return nil, unserved("content")
	}
	data, err := s.content.ReadBlob(key)
	if errors.Is(err, fs.ErrNotExist) && !errors.Is(err, ErrContentUnavailable) {
		return nil, callerror.Errorf("not_found", "content digest not found")
	}
	if err != nil {
		return nil, contentBackendError(err, "read immutable content")
	}
	value := spec.Base64(base64.StdEncoding.EncodeToString(data))
	out, err := json.Marshal(spec.StoreValueWire{Content: &value})
	if err != nil {
		return nil, callerror.Errorf("internal", "encode immutable content")
	}
	return &pb.GetOutput{Get: out}, nil
}

func (s *Store) putContent(arms map[string]any) (*pb.PutOutput, error) {
	value, present := arms["content"].(string)
	if err := climodel.ValidateGenerated("#PutInput", arms); err != nil || !present {
		return nil, callerror.Errorf("invalid", "invalid content input")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil {
		return nil, callerror.Errorf("invalid", "content is not canonical base64")
	}
	if s.content == nil {
		return nil, unserved("content")
	}
	digest, err := s.content.PutBlob(data)
	if err != nil {
		return nil, contentBackendError(err, "write immutable content")
	}
	out, err := json.Marshal(spec.PutOutput{Digest: spec.Digest(digest)})
	if err != nil {
		return nil, callerror.Errorf("internal", "encode content digest")
	}
	return &pb.PutOutput{Put: out}, nil
}
