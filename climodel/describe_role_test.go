package climodel

import (
	"testing"

	"github.com/opencharly/spec/spec"
)

// D-PROTO-5: the released validator, the one a plugin and core both check a `describe` reply with,
// accepts only methods of each key's role in the method table.
func TestDescribeListsOnlyMethodsOfTheKeysRole(t *testing.T) {
	check := func(method string) error {
		var out spec.DescribeOutput
		return DecodeGeneratedJSON("#DescribeOutput", []byte(`{"module":"github.com/opencharly/plugin-example","method":`+method+`}`), &out)
	}
	for name, method := range map[string]string{
		"a kind key with its role's methods":  `{"kind":{"example":["validate","resolve","migrate","build"]}}`,
		"a driver key with its role's method": `{"driver":{"pod":["realize","transition","status","venue"]}}`,
		"a verb key with check":               `{"verb":{"probe":["check"]}}`,
		"a subcommand key with run":           `{"subcommand":{"check":["run"]}}`,
	} {
		if err := check(method); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	for name, method := range map[string]string{
		"a kind key listing a driver method":      `{"kind":{"example":["realize"]}}`,
		"a verb key listing a kind method":        `{"verb":{"probe":["validate"]}}`,
		"a subcommand key listing another method": `{"subcommand":{"box":["build"]}}`,
		"a subcommand key listing a host method":  `{"subcommand":{"check":["get"]}}`,
		"a driver key listing a word of no table": `{"driver":{"pod":["frobnicate"]}}`,
		"a method listed twice":                   `{"verb":{"probe":["check","check"]}}`,
		"the host role, which no plugin serves":   `{"host":{"core":["get"]}}`,
	} {
		if err := check(method); err == nil {
			t.Errorf("%s was accepted: %s", name, method)
		}
	}
}
