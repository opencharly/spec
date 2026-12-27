package schemaparams

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAReferenceHasTheNameOfItsDefinition: a definition that gives itself a Go name has it wherever a field refers to it.
// An optional struct is left out when nobody set it, which omitempty alone does not do; a list, a map and a pointer are
// without more.
func TestAReferenceHasTheNameOfItsDefinition(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.cue"), []byte(`#Ref: {form!: string} @go(WireRef)
#Hand: string | {x!: string} @go(-)
#Plain: {form!: string}
#M: {
	one!:   #Ref
	may?:   #Ref
	many?:  [...#Ref]
	each?:  {[string]: #Ref}
	plain?: #Plain
	hand?:  #Hand
	ptr?:   #Plain @go(,type=*Plain)
	list?:  {x?: string} @go(,type=[]string)
	table?: {x?: string} @go(,type=map[string]string)
	nil?:   #Plain @go(,optional=nillable)
	word?:  string
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := Generate(dir, "params")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(src)), " ")
	for _, want := range []string{
		"type WireRef struct",
		"One WireRef `yaml:\"one,omitempty\" json:\"one\"`",
		"May WireRef `yaml:\"may,omitempty\" json:\"may,omitempty,omitzero\"`",
		"Many []WireRef `yaml:\"many,omitempty\" json:\"many,omitempty\"`",
		"Each map[string]WireRef `yaml:\"each,omitempty\" json:\"each,omitempty\"`",
		"Plain Plain `yaml:\"plain,omitempty\" json:\"plain,omitempty,omitzero\"`",
		"Hand Hand `yaml:\"hand,omitempty\" json:\"hand,omitempty,omitzero\"`",
		"Ptr *Plain `yaml:\"ptr,omitempty\" json:\"ptr,omitempty\"`",
		"List []string `yaml:\"list,omitempty\" json:\"list,omitempty\"`",
		"Table map[string]string `yaml:\"table,omitempty\" json:\"table,omitempty\"`",
		"Nil *Plain `yaml:\"nil,omitempty\" json:\"nil,omitempty\"`",
		"Word string `yaml:\"word,omitempty\" json:\"word,omitempty\"`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %s in\n%s", want, src)
		}
	}
}
