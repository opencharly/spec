package schema_test

import (
	"strings"
	"testing"
)

// TestACopyNamesAFileOfTheRepository pins D-SCH-7: in a document, a `copy` is a path below the
// repository root. It is never absolute, never leaves the root and names no variable.
func TestACopyNamesAFileOfTheRepository(t *testing.T) {
	for _, path := range []string{"motd", "box/shop/motd", "fixture/..motd"} {
		if err := unifyConcrete(t, "#File", `{copy: "`+path+`"}`); err != nil {
			t.Errorf("#File refused copy: %s: %v", path, err)
		}
	}
	for _, path := range []string{"", "/etc/motd", "~/motd", "../shared/motd", "box/../../motd", "box/..", "file/${ARCH}/tool"} {
		if err := unifyConcrete(t, "#File", `{copy: "`+path+`"}`); err == nil {
			t.Errorf("#File accepted copy: %q", path)
		}
	}
}

// TestACopiedFileIsItsContent pins D-IR-9: an action of the IR holds the digest of a copied file's
// content, never a path, and takes every other effect of a file as a document writes it.
func TestACopiedFileIsItsContent(t *testing.T) {
	digest := "sha256:" + strings.Repeat("0", 64)
	for _, effect := range []string{
		`copy: "` + digest + `", mode: "0755", owner: "redis"`,
		`content: "hello"`, `dir: true`, `link: "/etc/motd"`,
		`download: {url: "https://example.org/tool", sha256: "` + strings.Repeat("0", 64) + `"}`,
		`extract: {url: "https://example.org/tool.tar.gz", sha256: "` + strings.Repeat("0", 64) + `"}`,
	} {
		if err := unifyConcrete(t, "#ActionFile", `{path: "/opt/tool", `+effect+`}`); err != nil {
			t.Errorf("#ActionFile refused %s: %v", effect, err)
		}
	}
	for _, effect := range []string{`copy: "box/shop/motd"`, `copy: "` + digest + `", content: "hello"`, `mode: "0755"`} {
		if err := unifyConcrete(t, "#ActionFile", `{path: "/opt/tool", `+effect+`}`); err == nil {
			t.Errorf("#ActionFile accepted %s", effect)
		}
	}
}
