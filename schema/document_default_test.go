package schema_test

import "testing"

// The document's `default:` is a #DocumentDefault (DESIGN D-DEF-2, D-CANDY-10), the local document's
// plugin settings are its `section:` (D-STORE-2, D-STORE-15, D-STORE-16), and the `defaults:` block
// is gone. Each rejection below FAILS on the unmodified tree, where `defaults:` was a directive and
// neither `default:` nor `section:` existed.
func TestDocumentDefaultAndSection(t *testing.T) {
	for _, ok := range []string{
		`default: {image_registry: "ghcr.io/opencharly"}`,
		`default: {image_registry: "registry.example:5000/team/sub", publish: {page: {}}}`,
		`section: {build: {concurrency: 4, action_concurrency: "auto", action_concurrency_limit: 4, cache: "ci"}}`,
		`section: {build: {action_concurrency: 2, context_ignore: [".git"], cache: "none"}}`,
		`section: {operations: {retention: {image: 3, check_run: 3}}}`,
		`section: {"plugin-x": {anything: true}}`, // a third-party plugin's section is its own module's to type
	} {
		if _, err := buildkitDoc(t, ok); err != nil {
			t.Errorf("%s was rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`defaults: {registry: "ghcr.io/opencharly"}`,              // the retired block
		`default: {platform: ["linux/amd64"]}`,                    // a box field is never defaulted (D-DEF-2)
		`default: {registry: "ghcr.io/opencharly"}`,               // registry is image_registry now (D-CANDY-10)
		`default: {image_registry: "https://ghcr.io/opencharly"}`, // a registry, not a URL
		`section: {build: {stage_parallelism: 4}}`,                // renamed action_concurrency
		`section: {build: {jobs: 4}}`,                             // renamed concurrency
		`section: {build: {cache: "gha"}}`,                        // renamed ci (D-NAME-3)
		`section: {build: {buildkit: {}}}`,                        // renamed daemon
		`section: {build: {concurrency: 0}}`,                      // a count is >= 1
		`section: {operations: {keep_images: 3}}`,                 // renamed retention.image
		`section: {operations: {retention: {images: 3}}}`,         // singular keys (D-NAME-1)
	} {
		if _, err := buildkitDoc(t, bad); err == nil {
			t.Errorf("%s must be rejected", bad)
		}
	}
}
