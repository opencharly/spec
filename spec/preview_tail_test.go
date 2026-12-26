package spec

import (
	"fmt"
	"strings"
	"testing"
)

func TestTailPreview(t *testing.T) {
	var many strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&many, "line-%d\n", i)
	}
	cases := []struct {
		name, in string
		want     func(string) bool
	}{
		{"short is unchanged", "  ok\n", func(o string) bool { return o == "ok" }},
		{"many lines keep the last 40", many.String(), func(o string) bool {
			return strings.HasPrefix(o, "…\nline-61\n") && strings.HasSuffix(o, "line-100") && strings.Count(o, "\n") == 40
		}},
		{"a long line keeps its end", strings.Repeat("a", 5000) + "END", func(o string) bool {
			return strings.HasPrefix(o, "…\n") && strings.HasSuffix(o, "END") && len(o) == len("…\n")+4000
		}},
	}
	for _, c := range cases {
		if got := TailPreview(c.in); !c.want(got) {
			t.Errorf("%s: got %q", c.name, got)
		}
	}
}
