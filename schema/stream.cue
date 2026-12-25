package schema

// D-PROTO-10: the stream of a `stream` method, tagged by kind: terminal I/O for `run` and `exec`, output
// for every other one. The protocol carries the arm in `stream_json` and the call's id in `call_id`.
_stream: {stdin: {}, stdout: {}, stderr: {}} @vocab(spec)
_streamWord: [for w, _ in _stream {w}]
#StreamAlt: {
	chunk: {chunk!: #StreamChunk, #CallFields...}
	resize: {resize!: #StreamResize, #CallFields...}
	exit: {exit!: #StreamExit, #CallFields...}
} @go(-) @owner(core)
#Stream: or([for _, a in #StreamAlt {a}]) @go(Stream,type=StreamWire)

#StreamChunk: {stream!: or(_streamWord), data!: #Base64} @owner(core)
#StreamResize: {height!: #Count, width!: #Count} @owner(core)
#StreamExit: {exit_status!: int} @owner(core)
