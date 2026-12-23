package schema_test

import "testing"

func TestCandySharedContent(t *testing.T) {
	const entries = `package: ["ripgrep", "npm:plain", {name: "pip:configured", config: {option: "fast"}}],
		package_repo: {example: {url: "https://example.com/"}},
		file: {"/etc/example": {content: "hello"}},
		path_append: ["/opt/bin"],
		var: {PORT: "8080"},
		service: {example: {working_dir: "/opt"}},
		user: {example: {}},
		mount: {example: {path: "/var/lib/example"}},
		export: {example: {path: "/opt/bin/example", mode: "0755"}}`
	for _, tc := range []struct {
		name, body string
		wantError  bool
	}{
		{"candy and override share every content field", `{description: "tooling", ` + entries + `, os_override: {arch: {` + entries + `}}}`, false},
		{"override rejects identity field", `{description: "tooling", os_override: {arch: {description: "not content"}}}`, true},
		{"override rejects invalid selector", `{description: "tooling", os_override: {"Arch Linux": {package: ["ripgrep"]}}}`, true},
		{"relative paths rejected on candy", `{description: "tooling", path_append: ["relative"]}`, true},
		{"relative paths rejected in override", `{description: "tooling", os_override: {arch: {path_append: ["relative"]}}}`, true},
		{"repository metadata not silently accepted", `{description: "tooling", package_repo: {example: {url: "https://example.com/", repo_gpgcheck: true}}}`, true},
		{"a locator names any manager word (D-IR-7)", `{description: "tooling", package: ["apt:rg"]}`, false},
		{"a locator prefix that is no word", `{description: "tooling", package: ["Apt:rg"]}`, true},
		{"OS package cannot carry manager config", `{description: "tooling", package: [{name: "ripgrep", config: {option: "fast"}}]}`, true},
		{"legacy distro and COPR rejected", `{description: "tooling", distro: {fedora: {copr: ["fixture/old"]}}}`, true},
		{"legacy description rejected by target shape", `{description: "tooling", package: [{name: "ripgrep", description: "legacy"}]}`, true},
		{"duplicate scalar package rejected", `{description: "tooling", package: ["ripgrep", "ripgrep"]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := defShape(t, "#Candy", tc.body)
			if (err != nil) != tc.wantError {
				t.Fatalf("want rejection %v; got %v", tc.wantError, err)
			}
		})
	}
}
