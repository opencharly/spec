package spec

// verb_context.go — DoMode, the act/assert/instruct axis of a step.

// DoMode is the act/assert/instruct axis. act = perform a side-effect; assert = run the
// matchers (read-only); instruct = hand free-form text to the agent grader.
type DoMode string

const (
	DoAct      DoMode = "act"
	DoAssert   DoMode = "assert"
	DoInstruct DoMode = "instruct"
)

// StepDoMode maps the step keyword to the act/assert/instruct dispatch enum.
func StepDoMode(s *Step) DoMode {
	switch {
	case s.Run != "":
		return DoAct
	case s.Check != "":
		return DoAssert
	case s.IsHarness():
		return DoInstruct
	}
	return DoAssert
}

// ExecContext is where a step runs. Its context list
// declares legality; the active engine supplies the running context and skips ops whose
// context set does not include it.
type ExecContext string

const (
	CtxBuild   ExecContext = "build"
	CtxDeploy  ExecContext = "deploy"
	CtxRuntime ExecContext = "runtime"
)
