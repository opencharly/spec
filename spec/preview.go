package spec

import "strings"

// TrimPreview truncates s to a 200-char preview (trailing "…") for compact
// check-output display. Homed in the fabric slice github.com/opencharly/spec/spec
// (the same fabric-primitive class as shellquote.ShellQuote) so both the executor slice
// (spec/exec) and kit reach the ONE copy — kit re-exports it (kit.TrimPreview)
// so its existing callers compile unchanged (R3, single source).
func TrimPreview(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

// TailPreview keeps the end of s for a failure report: the last 40 lines, at most 4000 bytes,
// behind a leading "…" when it cut. The lines that say what failed come last, so a report of a
// command that failed after much output quotes this and not TrimPreview's first 200 characters.
func TailPreview(s string) string {
	const maxLines, maxBytes = 40, 4000
	s = strings.TrimSpace(s)
	cut := false
	if lines := strings.Split(s, "\n"); len(lines) > maxLines {
		s = strings.Join(lines[len(lines)-maxLines:], "\n")
		cut = true
	}
	if len(s) > maxBytes {
		s = s[len(s)-maxBytes:]
		cut = true
	}
	if cut {
		return "…\n" + s
	}
	return s
}
