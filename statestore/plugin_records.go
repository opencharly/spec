package statestore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// pluginRecordStore binds the record namespace before creating its directory.
func (s *Store) pluginRecordStore(scope *Scope, name spec.Name) (*Store, spec.Ref, error) {
	if scope == nil || strings.TrimSpace(scope.RecordPlugin) == "" {
		return nil, "", status.Error(codes.PermissionDenied, "record requires the host's calling plugin")
	}
	digest := sha256.Sum256([]byte(scope.RecordPlugin))
	owner := spec.Ref(hex.EncodeToString(digest[:]))
	if err := checkKey(owner, name); err != nil {
		return nil, "", grpcError(err)
	}
	if s.recordDir == "" {
		return nil, "", status.Error(codes.Unavailable, "plugin record root is not configured")
	}
	if err := os.MkdirAll(s.recordDir, recordDirMode); err != nil {
		return nil, "", status.Errorf(codes.Unavailable, "open plugin records: %v", err)
	}
	return &Store{dir: s.recordDir}, owner, nil
}

func (s *Store) getPluginRecord(scope *Scope, name spec.Name) (*pb.GetOutput, error) {
	store, owner, err := s.pluginRecordStore(scope, name)
	if err != nil {
		return nil, err
	}
	value, err := store.getValue(owner, name)
	if err != nil {
		return nil, grpcError(err)
	}
	out, err := json.Marshal(spec.StoreValueWire{Record: &value})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "encode #StoreValue: %v", err)
	}
	return &pb.GetOutput{Get: out}, nil
}

func (s *Store) putPluginRecord(scope *Scope, name spec.Name, value spec.Opaque) (*pb.PutOutput, error) {
	store, owner, err := s.pluginRecordStore(scope, name)
	if err != nil {
		return nil, err
	}
	digest, err := store.putValue(owner, name, value)
	if err != nil {
		return nil, grpcError(err)
	}
	out, err := json.Marshal(spec.PutOutput{Digest: digest})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "encode #PutOutput: %v", err)
	}
	return &pb.PutOutput{Put: out}, nil
}
