package statestore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"

	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// pluginRecordStore binds the record namespace before creating its directory.
func (s *Store) pluginRecordStore(scope *Scope) (*Store, spec.Ref, error) {
	if scope == nil || strings.TrimSpace(scope.RecordPlugin) == "" {
		return nil, "", callerror.Errorf("internal", "record requires the host's calling plugin")
	}
	digest := sha256.Sum256([]byte(scope.RecordPlugin))
	owner := spec.Ref(hex.EncodeToString(digest[:]))
	if s.recordDir == "" {
		return nil, "", callerror.Errorf("unavailable", "plugin record root is not configured")
	}
	if err := os.MkdirAll(s.recordDir, recordDirMode); err != nil {
		return nil, "", callerror.Errorf("unavailable", "open plugin records: %v", err)
	}
	return &Store{dir: s.recordDir}, owner, nil
}

func (s *Store) getPluginRecord(scope *Scope, name spec.Name) (*pb.GetOutput, error) {
	store, owner, err := s.pluginRecordStore(scope)
	if err != nil {
		return nil, err
	}
	value, err := store.getValue(owner, name)
	if err != nil {
		return nil, grpcError(err)
	}
	out, err := json.Marshal(spec.StoreValueWire{Record: &value})
	if err != nil {
		return nil, callerror.Errorf("internal", "encode #StoreValue: %v", err)
	}
	return &pb.GetOutput{Get: out}, nil
}

func (s *Store) putPluginRecord(scope *Scope, name spec.Name, value spec.Opaque) (*pb.PutOutput, error) {
	store, owner, err := s.pluginRecordStore(scope)
	if err != nil {
		return nil, err
	}
	digest, err := store.putValue(owner, name, value)
	if err != nil {
		return nil, grpcError(err)
	}
	out, err := json.Marshal(spec.PutOutput{Digest: digest})
	if err != nil {
		return nil, callerror.Errorf("internal", "encode #PutOutput: %v", err)
	}
	return &pb.PutOutput{Put: out}, nil
}

func (s *Store) listPluginRecords(scope *Scope) (*pb.ListOutput, error) {
	store, owner, err := s.pluginRecordStore(scope)
	if err != nil {
		return nil, err
	}
	release, err := store.lock(owner)
	if err != nil {
		return nil, grpcError(err)
	}
	defer func() { _ = release() }()
	names, err := store.names(owner)
	if err != nil {
		return nil, grpcError(err)
	}
	out, err := json.Marshal(spec.NameList{Name: names})
	if err != nil {
		return nil, callerror.Errorf("internal", "encode #NameList: %v", err)
	}
	return &pb.ListOutput{List: out}, nil
}

func (s *Store) deletePluginRecord(scope *Scope, name spec.Name) (*pb.DeleteOutput, error) {
	store, owner, err := s.pluginRecordStore(scope)
	if err != nil {
		return nil, err
	}
	if err := store.deleteValue(owner, name); err != nil {
		return nil, grpcError(err)
	}
	return &pb.DeleteOutput{}, nil
}
