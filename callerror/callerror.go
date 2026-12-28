// Package callerror is how a failed call delivers its #Error: as the gRPC status of its code, with the whole
// #Error in the details of the status (D-PROTO-7). A failed call has no reply that could hold one.
package callerror

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/opencharly/spec/climodel"
	"github.com/opencharly/spec/spec"
)

// Error is an #Error, answered or received.
type Error struct{ Said spec.Error }

// Errorf is the #Error of one code.
func Errorf(code, format string, args ...any) error {
	return &Error{spec.Error{Code: code, Message: spec.Text(fmt.Sprintf(format, args...))}}
}

func (e *Error) Error() string {
	text := e.Said.Code + ": " + string(e.Said.Message)
	if e.Said.Identity != "" {
		text = string(e.Said.Identity) + ": " + text
	}
	if e.Said.Position != nil {
		text = fmt.Sprintf("%s:%d: %s", e.Said.Position.File, e.Said.Position.Line, text)
	}
	for _, d := range e.Said.Diagnostic {
		text += "\n  " + DiagnosticText(d)
	}
	return text
}

// DiagnosticText is a diagnostic, with the place in the value it is about.
func DiagnosticText(d spec.Diagnostic) string {
	if d.Path == "" {
		return d.Message
	}
	return d.Path + ": " + d.Message
}

// statusOf is the gRPC code of each word of `_errorCode`.
var statusOf = map[string]codes.Code{
	"invalid": codes.InvalidArgument, "not_found": codes.NotFound, "unmet": codes.FailedPrecondition,
	"conflict": codes.Aborted, "unavailable": codes.Unavailable,
	"cancelled": codes.Canceled, "deadline": codes.DeadlineExceeded, "internal": codes.Internal,
}

// GRPCStatus is the status a call that fails with e ends with. An error whose code is no word of `_errorCode` is
// `internal`, and says which code it had: the call must not end as if it had not failed.
func (e *Error) GRPCStatus() *status.Status {
	said := e.Said
	code, known := statusOf[said.Code]
	if !known {
		said.Code, said.Message = "internal", spec.Text(fmt.Sprintf("%s (%q is no code of an error)", said.Message, said.Code))
		code = codes.Internal
	}
	st := status.New(code, string(said.Message))
	raw, err := json.Marshal(said)
	if err != nil {
		return status.New(codes.Internal, err.Error())
	}
	var detail structpb.Struct
	if err := detail.UnmarshalJSON(raw); err != nil {
		return status.New(codes.Internal, err.Error())
	}
	with, err := st.WithDetails(&detail)
	if err != nil {
		return status.New(codes.Internal, err.Error())
	}
	return with
}

// Answer is err as the call it fails ends with it: an #Error or a status as it is, and every other error as
// `internal`.
func Answer(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return status.FromContextError(err).Err()
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	return Errorf("internal", "%s", err)
}

// Received is the #Error a call ended with, or nil: err is what the call returned, and reply the error_json of its
// reply, which an existing plugin still answers with (D-PLUG-9). A status that carries no #Error becomes one with
// its own code and text.
func Received(err error, reply []byte) error {
	if err == nil {
		if len(reply) == 0 {
			return nil
		}
		return received(reply)
	}
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	for _, detail := range st.Details() {
		if s, ok := detail.(*structpb.Struct); ok {
			raw, err := s.MarshalJSON()
			if err != nil {
				return Errorf("internal", "%s", err)
			}
			return received(raw)
		}
	}
	for code, of := range statusOf {
		if of == st.Code() {
			return Errorf(code, "%s", st.Message())
		}
	}
	return Errorf("internal", "%s", st.Message())
}

func received(raw []byte) error {
	var e Error
	if err := climodel.DecodeGeneratedJSON("#Error", raw, &e.Said); err != nil {
		return Errorf("internal", "the call failed with an answer that is no #Error: %s", err)
	}
	return &e
}
