package transport

import (
	"errors"
	"io"

	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
)

// StreamReply reads a streaming call to its end. Each #Stream arm goes to arm, as JSON, and the answer is the
// row's output, which the plugin sends as the last frame. A call that ends without its output has none: that
// is an error, as is a frame after the output or one that holds both.
func StreamReply(stream interface {
	Recv() (*pb.StreamFrame, error)
}, arm func([]byte) error) ([]byte, error) {
	var reply []byte
	for {
		frame, err := stream.Recv()
		switch {
		case errors.Is(err, io.EOF) && reply != nil:
			return reply, nil
		case errors.Is(err, io.EOF):
			return nil, callerror.Errorf("invalid", "the stream ended without the output of the call")
		case err != nil:
			return nil, err
		case reply != nil:
			return nil, callerror.Errorf("invalid", "a frame follows the output of the call, which is the last one")
		case (len(frame.StreamJson) == 0) == (len(frame.ReplyJson) == 0):
			return nil, callerror.Errorf("invalid", "a frame of a streaming call holds one arm of #Stream or the output of the call")
		case len(frame.ReplyJson) > 0:
			reply = frame.ReplyJson
		default:
			if err := arm(frame.StreamJson); err != nil {
				return nil, err
			}
		}
	}
}
