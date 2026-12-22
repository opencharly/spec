package spec

// step.go — a step of a plan. The arm table is CUE's (#StepAlt, schema/step.cue): it closes each intent's field set
// (D-VERB-5). The Go shape is one struct, because the generator cannot express a disjunction: the
// intent keyword says which arm a value is, and a check step's verb is its one remaining key.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// StepKeyword is the intent discriminator on a Step.
type StepKeyword string

const (
	KwRun          StepKeyword = "run"
	KwCheck        StepKeyword = "check"
	KwHarnessCheck StepKeyword = "harness_check"
	KwHarnessRun   StepKeyword = "harness_run"
)

// Step is one plan step: exactly one of Run/Check/HarnessCheck/HarnessRun is set.
type Step struct {
	Run          string `yaml:"run,omitempty" json:"run,omitempty"`
	Check        string `yaml:"check,omitempty" json:"check,omitempty"`
	HarnessCheck string `yaml:"harness_check,omitempty" json:"harness_check,omitempty"`
	HarnessRun   string `yaml:"harness_run,omitempty" json:"harness_run,omitempty"`

	// A run step runs Command or renders Render, never both.
	Command    string  `yaml:"command,omitempty" json:"command,omitempty"`
	Render     *Render `yaml:"render,omitempty" json:"render,omitempty"`
	Guard      *Guard  `yaml:"guard,omitempty" json:"guard,omitempty"`
	Background bool    `yaml:"background,omitempty" json:"background,omitempty"`
	Scope      string  `yaml:"scope,omitempty" json:"scope,omitempty"`

	ID      string `yaml:"id,omitempty" json:"id,omitempty"`
	RunAs   string `yaml:"run_as,omitempty" json:"run_as,omitempty"`
	Timeout string `yaml:"timeout,omitempty" json:"timeout,omitempty"`

	// check
	Retry         *Retry   `yaml:"retry,omitempty" json:"retry,omitempty"`
	On            *CheckOn `yaml:"on,omitempty" json:"on,omitempty"`
	ExitStatus    *int     `yaml:"exit_status,omitempty" json:"exit_status,omitempty"`
	Stdout        *Matcher `yaml:"stdout,omitempty" json:"stdout,omitempty"`
	Stderr        *Matcher `yaml:"stderr,omitempty" json:"stderr,omitempty"`
	ExpectNonZero bool     `yaml:"expect_non_zero,omitempty" json:"expect_non_zero,omitempty"`
	SkipExit      *int     `yaml:"skip_exit,omitempty" json:"skip_exit,omitempty"`
	// Phase is what a check or harness_check observes (#DeploymentPhase).
	Phase string `yaml:"phase,omitempty" json:"phase,omitempty"`

	// harness_check, harness_run
	Harness  string            `yaml:"harness,omitempty" json:"harness,omitempty"`
	Evidence []string          `yaml:"evidence,omitempty" json:"evidence,omitempty"`
	FailOn   []string          `yaml:"fail_on,omitempty" json:"fail_on,omitempty"`
	Artifact string            `yaml:"artifact,omitempty" json:"artifact,omitempty"`
	Image    []string          `yaml:"image,omitempty" json:"image,omitempty"`
	Mime     string            `yaml:"mime,omitempty" json:"mime,omitempty"`
	Expect   *Matcher          `yaml:"expect,omitempty" json:"expect,omitempty"`
	Llm      *Llm              `yaml:"llm,omitempty" json:"llm,omitempty"`
	Skill    []string          `yaml:"skill,omitempty" json:"skill,omitempty"`
	Tool     []string          `yaml:"tool,omitempty" json:"tool,omitempty"`
	Output   map[string]Opaque `yaml:"output,omitempty" json:"output,omitempty"`
	Turn     int               `yaml:"turn,omitempty" json:"turn,omitempty"`
	Cache    *AgentCache       `yaml:"cache,omitempty" json:"cache,omitempty"`
	Checkout []string          `yaml:"checkout,omitempty" json:"checkout,omitempty"`
	Redo     *Redo             `yaml:"redo,omitempty" json:"redo,omitempty"`

	// Verb is a check step's verb word and Input that key's value; on the wire they are the
	// one key `<Verb>: <Input>`.
	Verb  string `yaml:"-" json:"-"`
	Input any    `yaml:"-" json:"-"`

	// Venue and Origin are the runner's state, never written.
	Venue  string `yaml:"-" json:"-"`
	Origin string `yaml:"-" json:"-"`
}

// Guard is a run step's idempotence declaration (D-IR-2): exactly one field is set.
type Guard struct {
	Creates string `yaml:"creates,omitempty" json:"creates,omitempty"`
	Unless  string `yaml:"unless,omitempty" json:"unless,omitempty"`
}

// Render is the document a run step renders, from a schema or from a skeleton.
type Render struct {
	Schema       string `yaml:"schema,omitempty" json:"schema,omitempty"`
	Skeleton     string `yaml:"skeleton,omitempty" json:"skeleton,omitempty"`
	RenderFields `yaml:",inline"`
}

// DeploymentStep is a deployment's step and LabelStep an artifact's: the same struct, whose
// narrower arm sets the schema closes.
type (
	DeploymentStep = Step
	LabelStep      = Step
)

// stepFields is Step without its methods, so the codecs reuse the struct tags.
type stepFields Step

var (
	everyStepKeys   = []string{"id", "run_as", "timeout"}
	harnessStepKeys = append([]string{"harness", "evidence", "fail_on", "artifact", "image", "mime", "expect", "llm", "skill", "tool", "output", "turn", "cache", "checkout", "redo"}, everyStepKeys...)
	runStepKeys     = append([]string{"run", "command", "render", "guard", "background", "scope"}, everyStepKeys...)
	checkStepKeys   = append([]string{"check", "retry", "on", "exit_status", "stdout", "stderr", "expect_non_zero", "skip_exit", "phase"}, everyStepKeys...)
	gradedStepKeys  = append([]string{"harness_check", "phase"}, harnessStepKeys...)
	soloRunStepKeys = append([]string{"harness_run"}, harnessStepKeys...)
)

// StepArmKeys is the keys each intent writes, a check's verb key apart: the field sets of
// #StepAlt's arms, which a test holds equal to the schema's.
var StepArmKeys = map[StepKeyword][]string{
	KwRun:          runStepKeys,
	KwCheck:        checkStepKeys,
	KwHarnessCheck: gradedStepKeys,
	KwHarnessRun:   soloRunStepKeys,
}

// verbKey returns a check step's verb, the one key its arm does not own, or "" for another
// intent, which carries none.
func verbKey(keys []string) (string, error) {
	var intents []string
	for keyword := range StepArmKeys {
		if slices.Contains(keys, string(keyword)) {
			intents = append(intents, string(keyword))
		}
	}
	if len(intents) != 1 {
		sort.Strings(intents)
		return "", fmt.Errorf("a step carries exactly one of %s; got [%s]", strings.Join(StepKeywords, ", "), strings.Join(intents, ", "))
	}
	intent := StepKeyword(intents[0])
	var unknown []string
	for _, k := range keys {
		if !slices.Contains(StepArmKeys[intent], k) {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	switch {
	case intent != KwCheck && len(unknown) > 0:
		return "", fmt.Errorf("a %s step takes no key %q", intent, unknown[0])
	case intent == KwCheck && len(unknown) != 1:
		return "", fmt.Errorf("a check step carries exactly one verb; got [%s]", strings.Join(unknown, ", "))
	case len(unknown) == 1:
		return unknown[0], nil
	}
	return "", nil
}

// UnmarshalYAML reads the authored step, taking the one key no field owns as the check's verb.
func (s *Step) UnmarshalYAML(node *yaml.Node) error {
	var raw map[string]yaml.Node
	if err := node.Decode(&raw); err != nil {
		return err
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	verb, err := verbKey(keys)
	if err != nil {
		return err
	}
	input, isVerb := raw[verb]
	delete(raw, verb)
	var rest yaml.Node
	if err := rest.Encode(raw); err != nil {
		return err
	}
	var f stepFields
	if err := rest.Decode(&f); err != nil {
		return err
	}
	if isVerb {
		if err := input.Decode(&f.Input); err != nil {
			return err
		}
		f.Verb = verb
	}
	*s = Step(f)
	return nil
}

// MarshalYAML writes the authored form, the verb as its own key.
func (s Step) MarshalYAML() (any, error) {
	var node yaml.Node
	if err := node.Encode(stepFields(s)); err != nil {
		return nil, err
	}
	if s.Verb != "" {
		var key, value yaml.Node
		if err := key.Encode(s.Verb); err != nil {
			return nil, err
		}
		if err := value.Encode(s.Input); err != nil {
			return nil, err
		}
		node.Content = append(node.Content, &key, &value)
	}
	return &node, nil
}

// UnmarshalJSON reads the wire form, which is the authored one.
func (s *Step) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	verb, err := verbKey(keys)
	if err != nil {
		return err
	}
	input, isVerb := raw[verb]
	delete(raw, verb)
	rest, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	var f stepFields
	if err := json.Unmarshal(rest, &f); err != nil {
		return err
	}
	if isVerb {
		if err := json.Unmarshal(input, &f.Input); err != nil {
			return err
		}
		f.Verb = verb
	}
	*s = Step(f)
	return nil
}

// MarshalJSON writes the authored form, the verb as its own key.
func (s Step) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(stepFields(s))
	if err != nil || s.Verb == "" {
		return data, err
	}
	verb, err := json.Marshal(map[string]any{s.Verb: s.Input})
	if err != nil {
		return nil, err
	}
	if bytes.Equal(data, []byte("{}")) {
		return verb, nil
	}
	return append(append(data[:len(data)-1], ','), verb[1:]...), nil
}

func (s *Step) keywords() map[StepKeyword]string {
	return map[StepKeyword]string{KwRun: s.Run, KwCheck: s.Check, KwHarnessCheck: s.HarnessCheck, KwHarnessRun: s.HarnessRun}
}

// CheckPhase is what a check or harness_check observes: the phase it writes, else the artifact
// when its verb can observe one and the deployment otherwise (D-VERB-7). It is empty for a step
// that is not a check.
func (s *Step) CheckPhase() string {
	switch {
	case s.Phase != "":
		return s.Phase
	case s.HarnessCheck != "" || (s.Check != "" && slices.Contains(ProtocolVerbs, s.Verb)):
		return "deployment"
	case s.Check != "":
		return "artifact"
	}
	return ""
}

// StepKind returns the step's intent keyword, and an error if zero or several are set.
func (s *Step) StepKind() (StepKeyword, error) {
	var set []string
	for keyword, text := range s.keywords() {
		if text != "" {
			set = append(set, string(keyword))
		}
	}
	sort.Strings(set)
	switch len(set) {
	case 0:
		return "", fmt.Errorf("step has no keyword (expected exactly one of: %s)", strings.Join(StepKeywords, ", "))
	case 1:
		return StepKeyword(set[0]), nil
	}
	return "", fmt.Errorf("step has multiple keywords (%s); exactly one is required", strings.Join(set, ", "))
}

// KeywordText returns the prose of the step's intent keyword.
func (s *Step) KeywordText() string {
	keyword, err := s.StepKind()
	if err != nil {
		return ""
	}
	return s.keywords()[keyword]
}

// IsHarness reports whether a harness grades or performs the step.
func (s *Step) IsHarness() bool { return s.HarnessCheck != "" || s.HarnessRun != "" }

// Mutates reports whether the step changes system state; a verify-only run skips it.
func (s *Step) Mutates() bool { return s.Run != "" || s.HarnessRun != "" }

// StringFields returns the string fields a ${NAME} reference expands in. A verb's input is
// expanded by its plugin.
func (s *Step) StringFields() []*string {
	fields := []*string{&s.Command, &s.ID, &s.RunAs, &s.Timeout}
	if s.Render != nil {
		fields = append(fields, &s.Render.Skeleton)
	}
	return fields
}

// InputStr reads a string field of the step's verb input.
func InputStr(s *Step, key string) string {
	fields, _ := s.Input.(map[string]any)
	v, _ := fields[key].(string)
	return v
}

// InputScalar returns the verb's input when the step names verb and writes it as a string.
func (s *Step) InputScalar(verb string) string {
	if s == nil || s.Verb != verb {
		return ""
	}
	v, _ := s.Input.(string)
	return v
}
