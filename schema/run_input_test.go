package schema_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/opencharly/spec/spec"
)

func TestRunInputIsSignedShape(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		accept     bool
	}{
		{"empty config", `{"config":{},"directory":"/tmp"}`, true},
		{"word-owned config", `{"config":{"selection":{"target":"demo"},"ordered":["a","b"]},"directory":"/srv/shop/docs","repo_root":"/srv/shop"}`, true},
		{"a dollar sign in a name", `{"config":{},"directory":"/srv/a$b","repo_root":"/srv/a$b"}`, true},
		{"missing config", `{"directory":"/tmp"}`, false},
		{"missing directory", `{"config":{},"repo_root":"/srv/shop"}`, false},
		{"relative directory", `{"config":{},"directory":"docs"}`, false},
		{"variable directory", `{"config":{},"directory":"${HOME}/shop"}`, false},
		{"relative root", `{"config":{},"directory":"/srv/shop","repo_root":"."}`, false},
		{"bare args", `{"args":["x"],"directory":"/tmp"}`, false},
		{"bad config array", `{"config":["x"],"directory":"/tmp"}`, false},
		{"output as JSON", `{"config":{},"directory":"/tmp","format":"json"}`, true},
		{"output as YAML", `{"config":{},"directory":"/tmp","format":"yaml"}`, false},
		{"caller in body", `{"config":{},"directory":"/tmp","caller":"someone"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := unifyConcrete(t, "#RunInput", tc.body)
			if (err == nil) != tc.accept {
				t.Fatalf("expected accepted=%v: %v", tc.accept, err)
			}
		})
	}
}

// TestAGoProgramNeedNotSetTheFormat: a message made from the Go type is one the definition accepts, also when the
// program does not set a field that has a default.
func TestAGoProgramNeedNotSetTheFormat(t *testing.T) {
	raw, err := json.Marshal(spec.RunInput{Config: spec.Opaque{}, Directory: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	if err := unifyConcrete(t, "#RunInput", string(raw)); err != nil {
		t.Errorf("%s is refused: %v", raw, err)
	}
}

func TestSubcommandReplacesCommandInRegistryVocabulary(t *testing.T) {
	if !slices.Contains(spec.ProviderClasses, "subcommand") || slices.Contains(spec.ProviderClasses, "command") {
		t.Fatalf("provider classes must include subcommand and not command: %v", spec.ProviderClasses)
	}
	if spec.PipelineClassRoutes["subcommand"] == "" || spec.PipelineClassRoutes["command"] != "" {
		t.Fatalf("workflow routes must include only the signed CLI class: %v", spec.PipelineClassRoutes)
	}
}

func TestDoneIsSignedEmptyReply(t *testing.T) {
	for _, tc := range []struct {
		body   string
		accept bool
	}{
		{`{}`, true},
		{`{"result":"unexpected"}`, false},
		{`{"exit_status":0}`, false},
		{`null`, false},
	} {
		if err := unifyConcrete(t, "#Done", tc.body); (err == nil) != tc.accept {
			t.Errorf("%s: expected accepted=%v: %v", tc.body, tc.accept, err)
		}
	}
}
