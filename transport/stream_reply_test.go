package transport

import (
	"errors"
	"io"
	"slices"
	"testing"

	pb "github.com/opencharly/spec/proto"
)

// frames is a stream that has been sent already, and ends with end.
type frames struct {
	sent []*pb.StreamFrame
	end  error
}

func (f *frames) Recv() (*pb.StreamFrame, error) {
	if len(f.sent) == 0 {
		return nil, f.end
	}
	next := f.sent[0]
	f.sent = f.sent[1:]
	return next, nil
}

func TestAStreamingCallEndsWithItsOutput(t *testing.T) {
	arm := func(text string) *pb.StreamFrame { return &pb.StreamFrame{StreamJson: []byte(text)} }
	output := func(text string) *pb.StreamFrame { return &pb.StreamFrame{ReplyJson: []byte(text)} }
	broken := errors.New("the plugin failed")
	for name, test := range map[string]struct {
		sent  []*pb.StreamFrame
		end   error
		reply string
		arms  []string
		fails bool
	}{
		"arms, then the output":      {[]*pb.StreamFrame{arm("1"), arm("2"), output("{}")}, io.EOF, "{}", []string{"1", "2"}, false},
		"the output alone":           {[]*pb.StreamFrame{output("{}")}, io.EOF, "{}", nil, false},
		"no output":                  {[]*pb.StreamFrame{arm("1")}, io.EOF, "", []string{"1"}, true},
		"a frame after the output":   {[]*pb.StreamFrame{output("{}"), arm("1")}, io.EOF, "", nil, true},
		"two outputs":                {[]*pb.StreamFrame{output("{}"), output("{}")}, io.EOF, "", nil, true},
		"both in one frame":          {[]*pb.StreamFrame{{StreamJson: []byte("1"), ReplyJson: []byte("{}")}}, io.EOF, "", nil, true},
		"an empty frame":             {[]*pb.StreamFrame{{}, output("{}")}, io.EOF, "", nil, true},
		"a failure after the output": {[]*pb.StreamFrame{output("{}")}, broken, "", nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			var arms []string
			reply, err := StreamReply(&frames{test.sent, test.end}, func(a []byte) error { arms = append(arms, string(a)); return nil })
			if (err != nil) != test.fails || string(reply) != test.reply || !slices.Equal(arms, test.arms) {
				t.Errorf("reply %q, arms %q, error %v", reply, arms, err)
			}
			if errors.Is(test.end, broken) && !errors.Is(err, broken) {
				t.Errorf("the failure of the call is lost: %v", err)
			}
		})
	}
	if _, err := StreamReply(&frames{[]*pb.StreamFrame{arm("1"), output("{}")}, io.EOF}, func([]byte) error { return broken }); !errors.Is(err, broken) {
		t.Errorf("a receiver that fails does not end the call: %v", err)
	}
}
