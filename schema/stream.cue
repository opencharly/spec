package schema

// D-PROTO-10: the stream of a `stream` method, tagged by kind: terminal I/O for `run`, `exec` and
// `console`, the archive for `copy`, output for every other one. A frame of the protocol carries one
// message, in `stream_json`.
_stream: {stdin: {}, stdout: {}, stderr: {}} @vocab(spec)
_streamWord: [for w, _ in _stream {w}]
#StreamAlt: {
	chunk: {chunk!: #StreamChunk}
	resize: {resize!: #StreamResize}
	exit: {exit!: #StreamExit}
} @go(-) @owner(core)
#Stream: or([for _, a in #StreamAlt {a}]) @go(Stream,type=StreamWire)

#StreamChunk: {stream!: or(_streamWord), data!: #Base64} @owner(core)
#StreamResize: {height!: #Count, width!: #Count} @owner(core)
#StreamExit: {exit_status!: int} @owner(core)
