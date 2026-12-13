package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// A candy and a box may carry `default:`, the node form of a default (D-DEF-2, DESIGN.cue
// #CandyFields): a partial of the fields a pod or vm writes, closed like #NodeDefault itself.
func TestCandyAndBoxNodeDefault(t *testing.T) {
	v := compileShipped(t)
	ctx := cuecontext.New()
	for def, base := range map[string]string{
		"#Candy": `description: "d"`,
		"#Box":   `from: "builder:pac"`,
	} {
		check := func(def, body string) error {
			u := v.LookupPath(cue.ParsePath(def)).Unify(ctx.CompileString(body))
			if u.Err() != nil {
				return u.Err()
			}
			return u.Validate()
		}
		if err := check(def, base+`, default: {publish: {default: {}}, mount: {data: {name: "data"}}}`); err != nil {
			t.Errorf("%s refused a node default: %v", def, err)
		}
		for _, bad := range []string{`default: {mount: {data: {nam3: "data"}}}`, `default: {disposable: true}`} {
			if check(def, base+", "+bad) == nil {
				t.Errorf("%s accepted %s", def, bad)
			}
		}
	}
}
