package exec

import (
	"context"
	"encoding/json"
)

// CallHeader is the served call's header as it crosses a request's header_json field
// (DESIGN §4.5 #CallHeader, D-PROTO-12): the call_id of the core call this plugin serves, the
// registry key of the call, and the call's project and budget. A plugin never mints one — it is
// threaded from the row the plugin is answering through ContextWithCallHeader.
type CallHeader struct {
	CallID   string `json:"call_id"`
	Key      string `json:"key,omitempty"`
	Project  string `json:"project,omitempty"`
	Deadline string `json:"deadline,omitempty"`
	Grace    string `json:"grace,omitempty"`
}

// callHeaderKey keys the served call's header on the call context.
type callHeaderKey struct{}

// ContextWithCallHeader threads the served call's header onto ctx, so an outgoing exec row sent
// under it carries that call's call_id and header (D-PROTO-12). A header without a call_id is
// not a served call's header and is ignored.
func ContextWithCallHeader(ctx context.Context, h CallHeader) context.Context {
	return context.WithValue(ctx, callHeaderKey{}, h)
}

// CallHeaderFromContext recovers the threaded header, if the caller supplied one.
func CallHeaderFromContext(ctx context.Context) (CallHeader, bool) {
	h, ok := ctx.Value(callHeaderKey{}).(CallHeader)
	return h, ok && h.CallID != ""
}

// json encodes h for the wire's header_json field; nil when h carries no call_id.
func (h CallHeader) json() []byte {
	if h.CallID == "" {
		return nil
	}
	// CallHeader holds five strings, so json.Marshal cannot fail here.
	b, _ := json.Marshal(h)
	return b
}
