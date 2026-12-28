package climodel

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/spec"
)

// limit is a schema of its own, as a plugin has one: a definition with two forms.
const limit = `
#LimitCheck: {disk!: #Disk} | {memory!: {byte!: int}}
#Disk: {path!: string, unit?: "byte" | "block", count?: int & >=0, present: *true | bool}
table: disk: input: #Disk
`

// A refused message says which definition and which field is wrong, and never repeats the value, which may be a
// secret (D-PROTO-6, D-SEC-1).
func TestARefusedMessageNamesThePlaceAndNotTheValue(t *testing.T) {
	ctx := cuecontext.New()
	schema := ctx.CompileString(limit)
	for name, c := range map[string]struct{ message, want string }{
		"a field it does not have":     {`{"disk":{"path":"/","bogus":1}}`, "#LimitCheck: disk.bogus: field not allowed"},
		"a form it does not have":      {`{"cpu":{}}`, "#LimitCheck: cpu: field not allowed"},
		"no form":                      {`{}`, "#LimitCheck: it has a value the definition does not allow"},
		"a word outside its set":       {`{"disk":{"path":"/","unit":"hunter2"}}`, "#LimitCheck: disk.unit: it has a value the definition does not allow"},
		"another type":                 {`{"disk":{"path":["hunter2"]}}`, "#LimitCheck: disk.path: it has a value the definition does not allow"},
		"a required field left out":    {`{"disk":{"unit":"byte"}}`, "#LimitCheck: disk.path: field is required but not present"},
		"a number out of its range":    {`{"disk":{"path":"/","count":-7}}`, "#LimitCheck: disk.count: it has a value the definition does not allow"},
		"a number CUE has not":         {`{"disk":{"path":"/","count":1e200000}}`, "#LimitCheck: disk.count: it has a value the definition does not allow"},
		"only such a number":           {`1e200000`, "#LimitCheck: it has a value the definition does not allow"},
		"one in a list":                {`{"a-b":[{"c":1e200000}]}`, `#LimitCheck: "a-b".c: it has a value the definition does not allow`},
		"a fraction for a whole":       {`{"disk":{"path":"/","count":1.0}}`, "#LimitCheck: disk.count: it has a value the definition does not allow"},
		"a field twice with one value": {`{"disk":{"path":"/","path":"/"}}`, "#LimitCheck: no valid JSON, or a field twice at /disk/path"},
		"null":                         {`null`, "#LimitCheck: it has a value the definition does not allow"},
		"nothing":                      {``, "#LimitCheck: no valid JSON"},
		"no JSON":                      {`hunter2`, "#LimitCheck: no valid JSON"},
		"two values":                   {`{"disk":{"path":"/"}} {}`, "#LimitCheck: more than one JSON value"},
	} {
		var got any
		if err := ReceiveJSON(ctx, schema, "#LimitCheck", []byte(c.message), &got); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %s", name, err, c.want)
		}
	}
	var got any
	err := ReceiveJSON(ctx, schema, "table.disk.input", []byte(`{"bogus":1,"path":"/"}`), &got)
	if want := "table.disk.input: bogus: field not allowed"; err == nil || err.Error() != want {
		t.Errorf("a definition inside a table: %v, want %s", err, want)
	}
	err = ReceiveJSON(ctx, schema, "#Disk", []byte(`{"unit":"hunter2","count":-7}`), &got)
	for _, field := range []string{"path", "unit", "count"} {
		if err == nil || strings.Count(err.Error(), field+": ") != 1 {
			t.Errorf("three places: %v, want %s once", err, field)
		}
	}
}

// The other ways to hold a value to a definition of the contract refuse it with the same words.
func TestEveryRefusalOfTheContractHidesTheValue(t *testing.T) {
	message := []byte(`{"secret":"hunter2 is no base64","key":"db"}`)
	var put spec.PutInputWire
	for name, err := range map[string]error{
		"DecodeReceivedJSON":  DecodeReceivedJSON("#PutInput", message, &put),
		"DecodeGeneratedJSON": DecodeGeneratedJSON("#PutInput", message, &put),
		"ValidateGenerated":   ValidateGenerated("#PutInput", map[string]any{"secret": "hunter2 is no base64", "key": "db"}),
	} {
		if err == nil || !strings.Contains(err.Error(), "secret: ") || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: %v, want its field secret and not its value", name, err)
		}
	}
}

// Messages read at once share the schema. Each arrives whole: a whole number stays exact, and a field left out has
// its default.
func TestAMessageArrivesWhole(t *testing.T) {
	ctx := cuecontext.New()
	schema := ctx.CompileString(limit)
	const exact = int64(1)<<53 + 1 // no float64 holds it
	var reads sync.WaitGroup
	for i := range int64(64) {
		reads.Go(func() {
			var got struct {
				Disk struct {
					Path    string
					Count   int64
					Present bool
				}
			}
			err := ReceiveJSON(ctx, schema, "#LimitCheck", fmt.Appendf(nil, `{"disk":{"path":"/%d","count":%d}}`, i, exact+i), &got)
			if want := fmt.Sprintf("{{/%d %d true}}", i, exact+i); err != nil || fmt.Sprint(got) != want {
				t.Errorf("read %v, %v, want %s", got, err, want)
			}
		})
	}
	reads.Wait()
}

// What JSON takes in a string arrives as it was sent, in a value and in a name: also the byte order mark, which CUE takes
// in none of its text, and an accent apart from its letter, which CUE joins with it there.
func TestAStringArrivesAsItWasSent(t *testing.T) {
	var all strings.Builder
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if utf8.ValidRune(r) {
			all.WriteRune(r)
		}
	}
	const apart, joined = "e\u0301", "\u00e9"
	for _, sent := range []map[string]string{
		{"\ufeffb": "\ufeffa"}, {`\` + "\ufeff": `\` + "\ufeff"}, {"c": all.String()}, {apart: apart}, {joined: joined}, {apart: "a", joined: "b"},
	} {
		payload, err := json.Marshal(sent)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]string
		if err := DecodeReceivedJSON("#Opaque", payload, &got); err != nil || !maps.Equal(got, sent) {
			t.Errorf("%d bytes with the names %+q: %v, and the names %+q", len(payload), slices.Collect(maps.Keys(sent)), err, slices.Collect(maps.Keys(got)))
		}
	}
}

// A number arrives with its value, and null as null. A whole one is no float, and one with a point is no whole one.
func TestANumberArrivesAsItWasSent(t *testing.T) {
	var got map[string]any
	if err := DecodeReceivedJSON("#Opaque", []byte(`{"n":[3,-7,3.0,1e3,-0.5,9223372036854775808,null,[],{"in":[1]}]}`), &got); err != nil {
		t.Fatal(err)
	}
	large, _ := new(big.Int).SetString("9223372036854775808", 10)
	want := []any{int64(3), int64(-7), 3.0, 1e3, -0.5, large, nil, []any{}, map[string]any{"in": []any{int64(1)}}}
	list, _ := got["n"].([]any)
	if len(list) != len(want) {
		t.Fatalf("%v, want %v", got, want)
	}
	for i := range want {
		if fmt.Sprintf("%T %v", list[i], list[i]) != fmt.Sprintf("%T %v", want[i], want[i]) {
			t.Errorf("%d: %T %v, want %T %v", i, list[i], list[i], want[i], want[i])
		}
	}
}

// An empty value names its store as any other does: the Go type of a message keeps its arm. No arm is no message.
func TestAnEmptyValueKeepsItsStore(t *testing.T) {
	for definition, messages := range map[string][]string{
		"#StoreValue": {`{"secret":""}`, `{"secret":"eA=="}`, `{"content":""}`, `{"record":{}}`, `{"state":{}}`, `{"config":{}}`,
			`{"publication":{}}`, `{"document":[]}`, `{"node":{}}`, `{"command":[]}`, `{"plugin_package":{}}`},
		"#PutInput": {`{"key":"db","secret":""}`, `{"key":"db","secret":"eA=="}`, `{"content":""}`, `{"key":"cursor","record":{}}`},
	} {
		for _, sent := range append(messages, `{}`) {
			var message any = &spec.StoreValueWire{}
			if definition == "#PutInput" {
				message = &spec.PutInputWire{}
			}
			err := DecodeReceivedJSON(definition, []byte(sent), message)
			if (err != nil) != (sent == `{}`) {
				t.Errorf("%s %s: %v", definition, sent, err)
			}
			written, err := json.Marshal(message)
			var got, want map[string]any
			if err := errors.Join(err, json.Unmarshal(written, &got), json.Unmarshal([]byte(sent), &want)); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s %s is written as %s, %v", definition, sent, written, err)
			}
		}
	}
}
