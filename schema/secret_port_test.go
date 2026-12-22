package schema_test

import (
	"reflect"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

// shippedSchema compiles the SHIPPED schema (schema.FS through schemaconcat, the same path the runtime
// and `charly task cue-gen` use) and returns its root value.
func shippedSchema(t *testing.T) cue.Value {
	t.Helper()
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	return v
}

// TestAbsPathNamesAVariable: a path an author writes is absolute or starts with a variable, and a
// variable is written `${NAME}` (D-SCH-7).
func TestAbsPathNamesAVariable(t *testing.T) {
	path := shippedSchema(t).LookupPath(cue.ParsePath("#AbsPath"))
	ctx := cuecontext.New()
	accepted := func(src string) error { return path.Unify(ctx.CompileString(src)).Validate(cue.Concrete(true)) }
	for _, src := range []string{`"/etc/a"`, `"${HOME}/.config/a"`, `"/opt/${NAME}/a"`} {
		if err := accepted(src); err != nil {
			t.Errorf("%s: refused: %v", src, err)
		}
	}
	for _, src := range []string{`"etc/a"`, `"$HOME/a"`, `"/run/$NAME"`, `"/run/${name}"`, `"~/a"`} {
		if accepted(src) == nil {
			t.Errorf("%s: accepted", src)
		}
	}
}

// TestSecretUse: a `use:` of a secret names at most the host file its value comes from, a literal
// path (D-SEC-1, D-STORE-13).
func TestSecretUse(t *testing.T) {
	use := shippedSchema(t).LookupPath(cue.ParsePath("#SecretUse"))
	ctx := cuecontext.New()
	accepted := func(src string) error { return use.Unify(ctx.CompileString(src)).Validate(cue.Concrete(true)) }
	for _, src := range []string{`{}`, `{src: "/run/keys/db"}`, `{src: "~/.keys/db"}`, `{src: "$CHARLY_CONFIG_HOME/db"}`} {
		if err := accepted(src); err != nil {
			t.Errorf("%s: refused: %v", src, err)
		}
	}
	for _, src := range []string{`{src: "${HOME}/db"}`, `{src: "/run/$NAME"}`, `{src: "/a", dst: "/b"}`, `{src: "/a", optional: true}`} {
		if accepted(src) == nil {
			t.Errorf("%s: accepted", src)
		}
	}
}

// TestSecretUseCarriesNoValue: a value is no field of the type a document decodes into (D-SEC-1).
func TestSecretUseCarriesNoValue(t *testing.T) {
	use := reflect.TypeOf(spec.SecretUse{})
	if use.NumField() != 1 || use.Field(0).Name != "Src" {
		t.Fatalf("spec.SecretUse is %v, want the one field Src", use)
	}
}
