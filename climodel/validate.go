// Package climodel (github.com/opencharly/spec/climodel, #55 import-purity) holds the
// ValidateGenerated CUE-validation helper that checks a generated SDK value against its
// authoritative CUE definition, and re-exports the CLISubcommand authoring struct (the
// SDK-facing form of the proto CLISubcommand wire type). It is a fabric slice of the spec
// contract module — its only heavy dep is cuelang.org/go + the spec/schema +
// spec/schemaconcat slices (#55 Rule 2) — relocated from the github.com/opencharly/sdk root
// package. charly core imports this slice INSTEAD of the sdk root; the sdk root keeps a
// thin re-export during cutover then is deleted.
//
// CLISubcommand itself is NOT defined here anymore — it was RELOCATED to spec/capability
// (#55 import-purity, Rule 2: the plain authoring struct has no cuelang dependency, so it
// lives in the cuelang-free spec/capability slice rather than this cuelang-bearing slice,
// keeping cuelang confined to ValidateGenerated). This slice re-exports it
// (`type CLISubcommand = capability.CLISubcommand`) so its existing consumers (sdk/schema.go's
// CLISubcommand alias, sdk/kong_reflect.go's KongSubcommands, and this slice's own
// TestCLISubcommandFields) compile UNCHANGED.
//
// CLIModel itself is NOT defined here — it is REPOINTed: the generated #CLIModel already
// lives in spec/spec/cue_types_gen.go, so charly references spec.CLIModel directly (R3 — no
// duplicate). This slice carries only the SDK-facing authoring helpers that surround it.
package climodel

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	cuejson "cuelang.org/go/encoding/json"

	"github.com/opencharly/spec/capability"
	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// CLISubcommand is one DECLARED child of a class="command" capability's own CLI word — the
// SDK-facing authoring form (a Name+Help pair): the shape a plugin constructs in its
// ProvidedCapability.Subcommands list. It has no wire form: the `describe` reply (§4.4)
// carries no CLI tree.
//
// Relocated to spec/capability (#55 import-purity, Rule 2: the plain authoring struct has no
// cuelang dependency, so it lives in the cuelang-free spec/capability slice, keeping cuelang
// confined to this slice's ValidateGenerated). Re-exported here so existing consumers (sdk/schema.go's
// CLISubcommand alias, sdk/kong_reflect.go's KongSubcommands, and this slice's own
// TestCLISubcommandFields) compile UNCHANGED.
type CLISubcommand = capability.CLISubcommand

var generatedSchema struct {
	sync.Once
	ctx   *cue.Context
	value cue.Value
	err   error
}

// ValidateGenerated validates a generated SDK value against its CUE definition in the embedded
// schema, the one core and command plugins share. A shape core composes from the registry is open
// there (D-SCH-12), so a document is held to it by the composed document schema and not here.
func ValidateGenerated(definition string, value any) error {
	if err := loadGeneratedSchema(); err != nil {
		return err
	}
	return ValidateCUEValue(generatedSchema.ctx, generatedSchema.value, definition, value)
}

// DecodeGeneratedJSON strictly decodes one persisted or received JSON value
// into its generated Go type, then validates that typed value against the
// authoritative CUE definition. Typed decoding is required for fields such as
// []byte, whose standard JSON representation is base64 text but whose CUE value
// is bytes. Unknown fields and trailing JSON values are rejected before CUE
// validation so decoding cannot silently discard persisted input.
func DecodeGeneratedJSON(definition string, payload []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("decode JSON for %s: %w", definition, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("decode JSON for %s: trailing JSON value", definition)
		}
		return fmt.Errorf("decode JSON for %s: trailing data: %w", definition, err)
	}
	return ValidateGenerated(definition, dst)
}

// DecodeReceivedJSON is ReceiveJSON for a definition of this contract.
func DecodeReceivedJSON(definition string, payload []byte, dst any) error {
	if err := loadGeneratedSchema(); err != nil {
		return err
	}
	return ReceiveJSON(generatedSchema.ctx, generatedSchema.value, definition, payload, dst)
}

// ReceiveJSON holds one received JSON value to its definition in a schema compiled in ctx, such as a plugin's own,
// and decodes it into dst (D-PROTO-6). It judges the JSON itself, so a field the definition does not have, one written
// twice, null and an arm that is present and empty are refused, where a Go value has lost them; a field left out has
// its default. A definition with a field of bytes needs DecodeGeneratedJSON.
func ReceiveJSON(ctx *cue.Context, schemaValue cue.Value, definition string, payload []byte, dst any) error {
	_, held, err := receive(ctx, schemaValue, definition, payload)
	if err != nil {
		return err
	}
	return held.Decode(dst)
}

// receive is a JSON value as it was sent, and with the defaults of its definition.
func receive(ctx *cue.Context, schemaValue cue.Value, definition string, payload []byte) (sent, held cue.Value, err error) {
	if err := oneValue(payload); err != nil {
		return sent, held, fmt.Errorf("%s: %w", definition, err)
	}
	value, err := asSent(ctx, payload)
	if err != nil {
		return sent, held, fmt.Errorf("%s: %w", definition, err)
	}
	sent = ctx.Encode(value, cue.NilIsAny(false))
	held, err = hold(schemaValue, definition, sent)
	return sent, held, err
}

// asSent is a JSON value for cue.Context.Encode. Text of CUE would change it: there a name is in the composed form of
// Unicode, and a byte order mark is refused. A number is its literal, so a whole one stays apart from 1.0.
func asSent(ctx *cue.Context, payload []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, errors.New("no valid JSON")
	}
	return withLiterals(ctx, value, nil)
}

// withLiterals is value with each number as CUE reads it. at is the place of value in the message.
func withLiterals(ctx *cue.Context, value any, at []cue.Selector) (any, error) {
	var err error
	switch v := value.(type) {
	case json.Number:
		literal, err := cuejson.Extract("", []byte(v))
		if err != nil {
			return nil, err
		}
		number := ctx.BuildExpr(literal)
		if number.Err() != nil { // CUE has a largest exponent, and would name the whole message for it
			return nil, errors.New(placed(cue.MakePath(at...).String(), refusedValue))
		}
		return number, nil
	case []any:
		for i := range v {
			if v[i], err = withLiterals(ctx, v[i], at); err != nil {
				return nil, err
			}
		}
	case map[string]any:
		for name := range v {
			if v[name], err = withLiterals(ctx, v[name], append(slices.Clip(at), cue.Str(name))); err != nil {
				return nil, err
			}
		}
	}
	return value, nil
}

// oneValue refuses what is not one JSON value and an object that has a field twice, and says where.
func oneValue(payload []byte) error {
	decoder := jsontext.NewDecoder(bytes.NewReader(payload))
	_, err := decoder.ReadValue()
	if err == nil {
		if _, err = decoder.ReadToken(); errors.Is(err, io.EOF) {
			return nil
		}
		return errors.New("more than one JSON value")
	}
	if wrong, ok := errors.AsType[*jsontext.SyntacticError](err); ok && wrong.JSONPointer != "" {
		return fmt.Errorf("no valid JSON, or a field twice at %s", wrong.JSONPointer)
	}
	return errors.New("no valid JSON")
}

func loadGeneratedSchema() error {
	generatedSchema.Do(func() {
		generatedSchema.ctx = cuecontext.New()
		body, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
		if err != nil {
			generatedSchema.err = err
			return
		}
		generatedSchema.value = generatedSchema.ctx.CompileString(body)
		generatedSchema.err = generatedSchema.value.Err()
	})
	if generatedSchema.err != nil {
		return fmt.Errorf("compile SDK CUE schema: %w", generatedSchema.err)
	}
	return nil
}

// ValidateCUEValue encodes a Go value into CUE and validates it against a named
// definition in the compiled schema. Exported so the sdk root's SchemaValidator
// shim (and any other consumer) shares ONE validation path (R3 — no duplicate).
func ValidateCUEValue(ctx *cue.Context, schemaValue cue.Value, definition string, value any) error {
	input := ctx.Encode(value)
	if input.Err() != nil {
		return input.Err()
	}
	return ValidateCUEInput(schemaValue, definition, input)
}

// ValidateCUEInput validates an already-encoded CUE input against a named definition
// in the compiled schema. Exported so the sdk root's SchemaValidator shim shares ONE
// validation path (R3 — no duplicate).
func ValidateCUEInput(schemaValue cue.Value, definition string, input cue.Value) error {
	_, err := hold(schemaValue, definition, input)
	return err
}

// hold is the input with the defaults of its definition, or why the definition refuses it.
func hold(schemaValue cue.Value, definition string, input cue.Value) (cue.Value, error) {
	def := schemaValue.LookupPath(cue.ParsePath(definition))
	if !def.Exists() {
		return def, fmt.Errorf("CUE definition %s does not exist", definition)
	}
	held := input.Unify(def)
	if err := held.Validate(cue.Concrete(true)); err != nil {
		return held, refused(definition, chosen(def, input, err))
	}
	return held, nil
}

// chosen is what the form the input's own keys choose says of it, where the definition as a whole says only that no
// form takes it: CUE names no place for a wrong field inside a field of a form (D-PROTO-6). The keys choose the forms
// that require the most of the fields the input has; of several, the one that says least. Where none names a place,
// refusal stands.
func chosen(def, input cue.Value, refusal error) error {
	if places(refusal) {
		return refusal
	}
	best := refusal
	most, fewest := 0, 0
	for _, form := range forms(def) {
		has := required(form, input)
		if has == 0 || has < most {
			continue
		}
		err := input.Unify(form).Validate(cue.Concrete(true))
		if !places(err) {
			continue
		}
		if said := len(cueerrors.Errors(err)); has > most || said < fewest {
			best, most, fewest = err, has, said
		}
	}
	return best
}

// places says that CUE names a place in one of its errors.
func places(refusal error) bool {
	return slices.ContainsFunc(cueerrors.Errors(refusal), func(e cueerrors.Error) bool { return len(e.Path()) > 0 })
}

// forms are the forms of a definition that is one of several, each taken apart in turn; a definition of one form is
// that form.
func forms(def cue.Value) []cue.Value {
	// Evaluated, a definition that names other definitions shows the forms they name.
	op, args := def.Eval().Expr()
	if op != cue.OrOp {
		return []cue.Value{def}
	}
	var out []cue.Value
	for _, arm := range args {
		out = append(out, forms(arm)...)
	}
	return out
}

// required is how many of the fields the form requires the input has.
func required(form, input cue.Value) int {
	fields, err := form.Fields(cue.Optional(true))
	if err != nil {
		return 0
	}
	n := 0
	for fields.Next() {
		if fields.Selector().ConstraintType() == cue.RequiredConstraint &&
			input.LookupPath(cue.MakePath(cue.Str(fields.Selector().Unquoted()))).Exists() {
			n++
		}
	}
	return n
}

// refusedValue says that a value is wrong and not which it is.
const refusedValue = "it has a value the definition does not allow"

// placed is a reason with the place in the message it is about, if that is not the whole.
func placed(at, reason string) string {
	if at == "" {
		return reason
	}
	return at + ": " + reason
}

// refused names the places CUE reports, and never the value there, which may be a secret (D-SEC-1). Where a
// definition has several forms, CUE reports the forms too; the places inside them say what is wrong.
func refused(definition string, refusal error) error {
	all := cueerrors.Errors(refusal)
	var wrong []string
	for _, e := range all {
		path := e.Path()
		if slices.ContainsFunc(all, func(o cueerrors.Error) bool {
			return len(o.Path()) > len(path) && slices.Equal(o.Path()[:len(path)], path)
		}) {
			continue
		}
		reason, values := e.Msg()
		if len(values) > 0 {
			reason = refusedValue
		}
		reason = placed(strings.Join(path, "."), reason)
		if !slices.Contains(wrong, reason) {
			wrong = append(wrong, reason)
		}
	}
	return fmt.Errorf("%s: %s", definition, strings.Join(wrong, "; "))
}

// Native returns the external identifier of one word of a vocabulary table (S3): the `native`
// of the row `word` in the hidden table `table` of the embedded schema (D-NAME-3). A generator
// that writes a foreign system's own name (a cluster's image pull policy, say) reads it here,
// from the composed schema, rather than from a Go copy of the table (D-GEN-5). An unknown table,
// an unknown word, or a row without a `native` is an error.
func Native(table, word string) (string, error) {
	if err := loadGeneratedSchema(); err != nil {
		return "", err
	}
	// A hidden label is scoped to its package, so the table is found by its selector among the
	// schema's hidden fields rather than by a path naming a package qualifier.
	top, err := generatedSchema.value.Fields(cue.Hidden(true))
	if err != nil {
		return "", fmt.Errorf("iterate the schema: %w", err)
	}
	for top.Next() {
		if top.Selector().String() != table {
			continue
		}
		row := top.Value().LookupPath(cue.MakePath(cue.Str(word)))
		if !row.Exists() {
			return "", fmt.Errorf("%s has no word %q", table, word)
		}
		native, err := row.LookupPath(cue.ParsePath("native")).String()
		if err != nil {
			return "", fmt.Errorf("%s.%s has no native: %w", table, word, err)
		}
		return native, nil
	}
	return "", fmt.Errorf("the schema has no table %s", table)
}
