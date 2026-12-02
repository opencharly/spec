package container

// box_metadata_coneb_test.go — relocated from sdk/kit/box_metadata_test.go (#55 coneB build-render
// cone, Class A). The ExtractMetadata mechanism moved here (box_metadata_coneb.go); the tests
// exercise the same body, now in package container. The InspectLabels var overrides target
// container.InspectLabels — the var container.ExtractMetadata READS — so the stubs take effect
// (the kit/deploykit InspectLabels re-export vars are value-copies that no longer affect this body).

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestExtractMetadata_CheckLevel proves the check_level capability label round-trips:
// emitted from BoxConfig at build (normalized via ResolveCheckLevel), parsed back into
// spec.BoxMetadata at deploy.
func TestExtractMetadata_CheckLevel(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()

	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelVersion:    "1",
			spec.LabelBox:        "x",
			spec.LabelCheckLevel: "agent",
		}, nil
	}
	meta, err := ExtractMetadata("podman", "x")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if meta.CheckLevel != "agent" {
		t.Errorf("meta.CheckLevel = %q, want agent", meta.CheckLevel)
	}
}

// TestExtractMetadata_EnvObjectLabel proves the ai.opencharly.env label — baked
// as a JSON OBJECT from the image's spec.Box.Env map — parses back into
// meta.Env's []string KEY=VALUE form (sorted, via EnvMapToPairs). Decoding the
// object straight into []string was the writer/reader mismatch that failed every
// image with a box-level env: map ("cannot unmarshal object into []string").
func TestExtractMetadata_EnvObjectLabel(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelVersion: "2026.001.0000",
			spec.LabelBox:     "env-image",
			spec.LabelEnv:     `{"EMULATOR_NAME":"charly_avd_36","EMULATOR_API_LEVEL":"36","EMULATOR_DEVICE":"pixel_9a"}`,
		}, nil
	}
	meta, err := ExtractMetadata("podman", "env-image")
	if err != nil {
		t.Fatalf("ExtractMetadata must decode the env OBJECT label: %v", err)
	}
	want := []string{"EMULATOR_API_LEVEL=36", "EMULATOR_DEVICE=pixel_9a", "EMULATOR_NAME=charly_avd_36"} // sorted
	if !reflect.DeepEqual(meta.Env, want) {
		t.Fatalf("meta.Env: got %v want %v", meta.Env, want)
	}
}

// TestExtractMetadata_EnvAbsent: no env label → nil, no error.
func TestExtractMetadata_EnvAbsent(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{spec.LabelVersion: "2026.001.0000", spec.LabelBox: "no-env"}, nil
	}
	meta, err := ExtractMetadata("podman", "no-env")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Env != nil {
		t.Fatalf("expected nil env, got %v", meta.Env)
	}
}

// TestExtractMetadata_TerminalProfiles proves that the generated terminal
// profile contract survives the OCI metadata boundary. This is the boundary
// used by source-less deployments, including boxes reached through nested
// SSH/gRPC routes.
func TestExtractMetadata_TerminalProfiles(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()

	want := map[string]spec.TerminalProfile{
		"codex": {
			Name:            "codex",
			Entrypoint:      []string{"codex", "--no-alt-screen"},
			Cols:            120,
			Rows:            40,
			SemanticAdapter: "codex",
			Keys:            []string{"Enter", "Escape"},
			Signals:         []string{"SIGINT"},
			Persistence:     "required",
			Transcript:      "both",
		},
	}
	payload, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelVersion:          "2026.199.1330",
			spec.LabelBox:              "agent-box",
			spec.LabelTerminalProfiles: string(payload),
		}, nil
	}

	meta, err := ExtractMetadata("podman", "agent-box")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if !reflect.DeepEqual(meta.TerminalProfiles, want) {
		t.Fatalf("terminal profiles: got %#v want %#v", meta.TerminalProfiles, want)
	}
}

// TestExtractMetadata_SingularLabels proves the 2026-06 singular-label
// contract end-to-end on the read path: ExtractMetadata reads the SINGULAR
// `ai.opencharly.*` keys into the renamed BoxMetadata fields. The keys are
// written as LITERAL strings (not via the consts), so if any label const ever
// regresses to plural, ExtractMetadata — which reads via the const — won't find
// the literal key and the field stays empty, failing this test.
func TestExtractMetadata_SingularLabels(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()

	svcBlob, _ := json.Marshal([]spec.CapabilityService{{Name: "web", Init: "supervisord"}})
	envBlob, _ := json.Marshal(map[string]string{"OLLAMA_HOST": "http://{{.ContainerName}}:11434"})

	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			"ai.opencharly.version":     "2026.155.1801",
			"ai.opencharly.box":         "demo",
			"ai.opencharly.endpoint":    `{"web":{"port":8080,"protocol":"http"}}`,
			"ai.opencharly.service":     string(svcBlob),
			"ai.opencharly.env_provide": string(envBlob),
		}, nil
	}

	meta, err := ExtractMetadata("podman", "ghcr.io/opencharly/demo:test")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if ep, ok := meta.Endpoint["web"]; !ok || ep.Port != 8080 || ep.Protocol != "http" {
		t.Errorf("ai.opencharly.endpoint → meta.Endpoint: got %+v", meta.Endpoint)
	}
	if len(meta.Service) != 1 || meta.Service[0].Name != "web" {
		t.Errorf("singular ai.opencharly.service → meta.Service: got %+v", meta.Service)
	}
	if meta.EnvProvide["OLLAMA_HOST"] == "" {
		t.Errorf("singular ai.opencharly.env_provide → meta.EnvProvide: got %+v", meta.EnvProvide)
	}
}

// TestLabelConstantsAreSingular pins every renamed label const to its singular
// wire string. A regression to plural fails the suite — the contract guard.
func TestLabelConstantsAreSingular(t *testing.T) {
	pairs := []struct{ got, want string }{
		{spec.LabelEndpoint, "ai.opencharly.endpoint"},
		{spec.LabelVolume, "ai.opencharly.volume"},
		{spec.LabelAlias, "ai.opencharly.alias"},
		{spec.LabelHook, "ai.opencharly.hook"},
		{spec.LabelRoute, "ai.opencharly.route"},
		{spec.LabelSecret, "ai.opencharly.secret"},
		{spec.LabelService, "ai.opencharly.service"},
		{spec.LabelSkill, "ai.opencharly.skill"},
		{spec.LabelEnvCandy, "ai.opencharly.env_candy"},
		{spec.LabelCandyVersion, "ai.opencharly.candy_version"},
		{spec.LabelPlatformFormat, "ai.opencharly.platform.format"},
		{spec.LabelBuilderUse, "ai.opencharly.builder.use"},
		{spec.LabelBuilderProvide, "ai.opencharly.builder.provide"},
		{spec.LabelEnvProvide, "ai.opencharly.env_provide"},
		{spec.LabelEnvRequire, "ai.opencharly.env_require"},
		{spec.LabelEnvAccept, "ai.opencharly.env_accept"},
		{spec.LabelSecretAccept, "ai.opencharly.secret_accept"},
		{spec.LabelSecretRequire, "ai.opencharly.secret_require"},
		{spec.LabelMCPProvide, "ai.opencharly.mcp_provide"},
		{spec.LabelAgentProvide, "ai.opencharly.agent_provide"},
		{spec.LabelTerminalProfiles, "ai.opencharly.terminal_profiles"},
		{spec.LabelMCPRequire, "ai.opencharly.mcp_require"},
		{spec.LabelMCPAccept, "ai.opencharly.mcp_accept"},
	}
	for _, p := range pairs {
		if p.got != p.want {
			t.Errorf("label const = %q, want singular %q", p.got, p.want)
		}
	}
}

// TestExtractMetadata_SkillsLabel proves the ai.opencharly.skill label (the composed candies'
// skill definitions, a JSON array) parses back into spec.BoxMetadata.Skills — an image is
// self-describing. The wire shape migrated from a doc-pointer URL string to this array; a
// valid array must round-trip.
func TestExtractMetadata_SkillsLabel(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelVersion: "2026.218.1200",
			spec.LabelBox:     "ripgrep-app",
			spec.LabelSkill:   `[{"family":"tools","name":"ripgrep","owner":"ripgrep","description":"Fast recursive text search.","content":"# ripgrep\nbody"}]`,
		}, nil
	}
	meta, err := ExtractMetadata("podman", "ripgrep-app")
	if err != nil {
		t.Fatalf("ExtractMetadata must decode the skills label: %v", err)
	}
	if len(meta.Skills) != 1 {
		t.Fatalf("meta.Skills = %d entries, want 1: %+v", len(meta.Skills), meta.Skills)
	}
	s := meta.Skills[0]
	if s.Family != "tools" || s.Name != "ripgrep" || s.Owner != "ripgrep" || s.Content != "# ripgrep\nbody" {
		t.Fatalf("skills entry not round-tripped: %+v", s)
	}
}

// TestExtractMetadata_SkillsLabelMalformed proves a malformed skill label value (a pre-cutover
// image carrying the vestigial doc-pointer URL string, not JSON) FAILS the parse — the deliberate
// wire-shape cutover surfaces loudly rather than silently returning empty skills.
func TestExtractMetadata_SkillsLabelMalformed(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelVersion: "1",
			spec.LabelBox:     "old-image",
			spec.LabelSkill:   "https://github.com/opencharly/charly-plugins/blob/main/skills/old/SKILL.md",
		}, nil
	}
	if _, err := ExtractMetadata("podman", "old-image"); err == nil {
		t.Fatal("ExtractMetadata must FAIL on a malformed skills label value")
	}
}

// TestExtractMetadata_BoundaryIsBoxLabel — the charly-vs-non-charly boundary is
// ai.opencharly.box, NOT ai.opencharly.version. The schema-versioning removal
// cutover made an image composed only of local (in-tree) candies carry an EMPTY
// EffectiveVersion (no source git tag), so an image with a present box label and
// an EMPTY version label must STILL be recognized as an opencharly image. This
// fails under the old version-keyed boundary (which returned nil for the empty
// version) and passes under the box-keyed boundary.
func TestExtractMetadata_BoundaryIsBoxLabel(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()

	// (a) box present + version EMPTY → recognized, Version empty.
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelBox:     "local-only-app",
			spec.LabelVersion: "", // empty: no source git tag to derive from
		}, nil
	}
	meta, err := ExtractMetadata("podman", "localhost/local-only-app:test")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if meta == nil {
		t.Fatal("an image with a present ai.opencharly.box label and an EMPTY ai.opencharly.version must be recognized")
	}
	if meta.Box != "local-only-app" {
		t.Errorf("meta.Box = %q, want local-only-app", meta.Box)
	}
	if meta.Version != "" {
		t.Errorf("meta.Version = %q, want empty", meta.Version)
	}

	// (b) neither label → NOT an opencharly image.
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{}, nil
	}
	meta, err = ExtractMetadata("podman", "docker.io/library/alpine:latest")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if meta != nil {
		t.Fatal("an image with no ai.opencharly.box label must NOT be recognized as an opencharly image")
	}
}

// TestExtractMetadata_VolumeSharing proves the volume label's `sharing` survives the label →
// VolumeMount decode, and that a shared entry's resolved name carries the image-box shared
// prefix. The decode used to drop Sharing, so every shared volume reached the deploy as an
// exclusive one (measured live: `charly-<deploy>-shared-cache` instead of
// `charly-shared-<box>-shared-cache`).
func TestExtractMetadata_VolumeSharing(t *testing.T) {
	orig := InspectLabels
	defer func() { InspectLabels = orig }()
	InspectLabels = func(engine, imageRef string) (map[string]string, error) {
		return map[string]string{
			spec.LabelVersion: "2026.001.0000",
			spec.LabelBox:     "app",
			spec.LabelVolume:  `[{"name":"models","path":"/models","sharing":"shared"},{"name":"data","path":"/data"}]`,
		}, nil
	}
	meta, err := ExtractMetadata("podman", "app")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if len(meta.Volume) != 2 {
		t.Fatalf("volumes = %d, want 2", len(meta.Volume))
	}
	if got := meta.Volume[0]; got.VolumeName != "charly-shared-app-models" || got.ContainerPath != "/models" || got.Sharing != "shared" {
		t.Errorf("shared volume = %+v, want the shared name + sharing", got)
	}
	if got := meta.Volume[1]; got.VolumeName != "charly-app-data" || got.ContainerPath != "/data" || got.Sharing != "" {
		t.Errorf("exclusive volume = %+v, want the box name + no sharing", got)
	}
}
