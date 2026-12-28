// Package schemaretag is THE single struct-tag normalization contract for the
// schema→Go pipeline (R3).
//
// The params generator emits json tags only, but every committed
// `cue_types_gen.go` in this org carries yaml tags too — so the generation
// pipeline has a THIRD step after concatenation (`schemaconcat`) and generation
// (`schemaparams`): normalize the struct tags — an optional field's `,omitzero`
// becomes `,omitempty`, every json tag is doubled with a yaml tag of the same name
// (without the `,omitzero` that an optional struct has beside its `,omitempty`),
// and a bare yaml key gains `,omitempty`.
//
// That step used to live only inside `schemagen`, which no other module
// may import (Go's internal rule) — which is why a charly-native regeneration
// verb could not reuse it, and why the recipe had to be published as
// checkout-relative shell. It lives here now: `schemaparams` calls THIS, and the
// `charly`-side generation verb reaches it through `schemaparams`, so a generated
// file can never depend on which of them produced it.
//
// STANDALONE: depends only on the stdlib `regexp`, so its caller can import it
// without pulling in the packages it regenerates.
package schemaretag

import "regexp"

// reJSONOnlyTag matches a json tag that is the WHOLE tag literal — no yaml tag
// beside it. The leading backtick is what makes it "json-only": inside an already
// normalized `yaml:"x" json:"x"` the json part is preceded by a space, so a second
// pass cannot double it. That is what makes Normalize idempotent.
var reJSONOnlyTag = regexp.MustCompile("`json:\"([^\"]*?)(,omitzero)?\"`")

// reJSONOmitZero matches the option `cue exp gengotypes` gives an optional field
// (`json:"name,omitzero"`). The org's yaml library (go.yaml.in/yaml/v4) refuses any
// tag flag but omitempty, flow and inline with an error, and every generated type is also read and
// written as YAML, so the contract writes the optional field as `,omitempty` in both
// tags. Only the json tag of a field that may be a struct has `,omitzero` behind it.
var reJSONOmitZero = regexp.MustCompile(`json:"([^",]*),omitzero"`)

// reBareYamlKey matches a yaml tag whose value is a bare key with no options. A
// comma means it already carries `,omitempty` (or another option), so the second
// pass cannot append a second one.
var reBareYamlKey = regexp.MustCompile(`yaml:"([a-zA-Z][^",]*)"`)

// Normalize rewrites a gengotypes-generated Go file's struct tags: an optional
// field's `,omitzero` becomes `,omitempty`, every json-only tag gains a yaml tag of
// the same name without an `,omitzero`, and every bare yaml key gains `,omitempty`. It is idempotent, and it touches nothing but those two tag forms —
// so a caller can normalize a generated file repeatedly without churn.
func Normalize(src []byte) []byte {
	out := reJSONOmitZero.ReplaceAll(src, []byte(`json:"${1},omitempty"`))
	out = reJSONOnlyTag.ReplaceAll(out, []byte("`yaml:\"${1}\" json:\"${1}${2}\"`"))
	return reBareYamlKey.ReplaceAll(out, []byte(`yaml:"${1},omitempty"`))
}
