package climodel

import (
	"encoding/json"
	"fmt"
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

// Every character that JSON takes in a string arrives as it is, also the byte order mark, which CUE takes in none of
// its text. A key may have the mark too.
func TestEveryCharacterOfAStringArrives(t *testing.T) {
	var all strings.Builder
	for r := rune(0x20); r <= utf8.MaxRune; r++ {
		if utf8.ValidRune(r) && r != '"' && r != '\\' {
			all.WriteRune(r)
		}
	}
	for key, text := range map[string]string{"a": "\ufeff", "\ufeffb": "\ufeffa", `\` + "\ufeff": `\` + "\ufeff", "c": all.String()} {
		payload, err := json.Marshal(map[string]string{key: text})
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]string
		if err := DecodeReceivedJSON("#Opaque", payload, &got); err != nil || got[key] != text {
			t.Errorf("%+q, a text of %d bytes: %v", key, len(text), err)
		}
	}
}
