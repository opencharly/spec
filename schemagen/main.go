// Command schemagen is the dev-time companion code generator for the `spec`
// package. It is invoked ONLY at development time — by `charly task cue-gen` here,
// and by a CONSUMER repo's own generator task that runs it by module ref
// (`go run github.com/opencharly/spec/schemagen@<tag> -mode=params -schema=<dir>
// -pkg=<pkg> -out=<file>`), which is why it lives at the module root rather than
// under internal/ — one generator, no copied script per repo
// (opencharly/plugin-builder#10). It never runs at runtime and has two modes:
//
//	-mode=params -out=<file>   Concatenate schema/*.cue into one file
//	                           headed `package spec` + the file-level `@go(spec)`
//	                           attribute, and generate the Go types in-process
//	                           through schemaparams (CUE Go API).
//	-mode=vocab  -out=<file>   Compile the concatenation via the embedded
//	                           cuelang.org/go API and emit spec/vocab_gen.go
//	                           — the single-source vocabulary lists (kind keywords,
//	                           document directives, step keywords, contexts, the
//	                           step intent keywords, and the live-verb
//	                           method allowlists).
//
// CONCATENATION CONTRACT (R3): concatSchema replicates EXACTLY the mechanism the
// runtime uses in charly core (cue_schema.go) `sharedCueSchema` — every schema/*.cue
// file (its `package schema` clause normalized away by `schemaconcat`), sorted by
// name, joined with a trailing newline. The runtime
// reads the files from `//go:embed`; this tool reads them from disk (it runs at
// dev time with the working tree present). If you change the runtime
// concatenation order, change it here too — the two MUST stay byte-identical or
// the generated Go types drift from what the runtime validates.
//
// PARAM-GEN SCOPE (the two modes diverge by INPUT, not by mechanism): the
// `vocab` mode reads the FULL schema (every schema/*.cue) — it needs #Node's
// arms (node.cue) to derive KindWords, so its concatenation stays byte-identical
// to the runtime `sharedCueSchema`. The `params` mode (which feeds the in-process
// Go generator → the Go param structs) reads the schema MINUS node.cue: it
// defines the node-disjunction wrappers (#Node/#NodeDoc/#*Arm/#*Value), which
// the generator degrades to `map[string]any` and which are NOT charly param structs.
// (The egress validation schemas moved to candy/plugin-egress in M16, so they no
// longer live here to exclude.) The entity defs (#Box/#Deploy/#Step/#Vm/…) do not
// reference node.cue, so the exclusion is compile-clean. Both modes share the ONE concatSchema helper
// (R3); only the file filter differs.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"maps"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/errors"

	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/schemaparams"
)

func main() {
	mode := flag.String("mode", "", "params | vocab")
	schemaDir := flag.String("schema", "schema", "path to the schema/*.cue directory")
	pkg := flag.String("pkg", "spec", "Go package for the concat header (spec | params)")
	out := flag.String("out", "", "output file path")
	flag.Parse()

	if *out == "" {
		fatal("schemagen: -out is required")
	}
	switch *mode {
	case "params":
		if err := writeParams(*schemaDir, *out, *pkg); err != nil {
			fatal("schemagen params: %v", err)
		}
	case "vocab":
		if err := writeVocab(*schemaDir, *out); err != nil {
			fatal("schemagen vocab: %v", err)
		}
	default:
		fatal("schemagen: -mode must be params or vocab (got %q)", *mode)
	}
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
	os.Exit(1)
}

// excludeParamGen reports whether a schema/*.cue file is EXCLUDED from the
// param-gen concatenation (the generator input). node.cue defines the
// node-disjunction wrappers — not a charly param struct, and the generator
// degrades it to `map[string]any`. See the package doc PARAM-GEN SCOPE note. The vocab
// mode passes `nil` (no exclusion) so #Node's arms are present for KindWords.
// (The egress validation schemas moved to candy/plugin-egress in M16, so there
// are no egress_*.cue files here to exclude.)
func excludeParamGen(name string) bool {
	// node.cue: the node-disjunction wrappers (degrade to map[string]any).
	// (The #Migration validation-only defs moved to candy/plugin-migrate/schema/
	// per the kernel/plugin boundary law, so there is no migration.cue here.)
	return name == "node.cue"
}

// concatSchema delegates to schemaconcat.ConcatSchema — the SINGLE schema-concatenation
// contract shared with the runtime `sharedCueSchema` in charly core (cue_schema.go)
// (R3). The generator reads the working-tree files from disk (os.DirFS); the
// runtime reads its `//go:embed` FS; both feed the same helper, so the compiled
// schema and the generated Go types can never drift. A nil exclude includes
// every file (the full-schema concatenation the runtime uses).
func concatSchema(dir string, exclude func(name string) bool) (string, []string, error) {
	return schemaconcat.ConcatSchema(os.DirFS(dir), ".", exclude)
}

// specSource returns the concatenation headed with the `package <pkg>` clause and
// the file-level `@go(<pkg>)` attribute — what the generator reads to name the
// Go package it emits. pkg is "spec" for the core schema and "params" for a
// plugin's self-contained schema (same one concatenation contract — R3). The cue
// API (vocab mode) compiles the same string. The exclude filter scopes the
// param-gen input (see excludeParamGen).
func specSource(dir, pkg string, exclude func(name string) bool) (string, error) {
	body, _, err := concatSchema(dir, exclude)
	if err != nil {
		return "", err
	}
	return "package " + pkg + "\n\n@go(" + pkg + ")\n\n" + body, nil
}

// ----------------------------------------------------------------------------
// params mode — the ONE schema→Go pipeline (concatenation, module-aware compose,
// in-process generation, tag normalization)
// ----------------------------------------------------------------------------

// writeParams emits the GENERATED Go params file by calling the ONE pipeline
// (schemaparams): concatenate the param-gen schema subset under the `package <pkg>` +
// `@go(<pkg>)` header, compose it as a CUE module instance, generate the Go types
// in-process (CUE Go API, no `cue` CLI), normalize the struct tags. None of those steps
// is implemented here any more — that is what makes the pipeline ONE thing rather than
// a copy per caller. `excludeParamGen` (node.cue) is this caller's only difference,
// and it is a parameter.
func writeParams(dir, out, pkg string) error {
	src, err := schemaparams.GenerateExcluding(dir, pkg, excludeParamGen)
	if err != nil {
		return err
	}
	return os.WriteFile(out, src, 0o644)
}

func writeVocab(dir, out string) error {
	// FULL schema (nil exclude): the vocab generator needs #Node's arms
	// (node.cue) to derive KindWords, so this concatenation matches the runtime
	// sharedCueSchema (every schema/*.cue).
	src, err := specSource(dir, "spec", nil)
	if err != nil {
		return err
	}
	ctx := cuecontext.New()
	schema := ctx.CompileString(src)
	if schema.Err() != nil {
		return fmt.Errorf("compile schema: %v", errors.Details(schema.Err(), nil))
	}

	providerClasses, err := listValues(schema, "#ProviderClassNames")
	if err != nil {
		return err
	}
	capabilityTypes, err := listValues(schema, "_capabilityWord")
	if err != nil {
		return err
	}
	methodPermits, err := permitTable(schema, "method")
	if err != nil {
		return err
	}
	storePermits, err := permitTable(schema, "_store")
	if err != nil {
		return err
	}
	drivers, err := driverTable(schema)
	if err != nil {
		return err
	}
	pipelineClassRoutes, err := strMapDef(schema, "#PipelineClassRoutes")
	if err != nil {
		return err
	}
	kinds, err := nodeDiscriminators(schema)
	if err != nil {
		return err
	}
	resourceKinds, err := enumValues(schema, "#ResourceKind")
	if err != nil {
		return err
	}
	distroFormats, err := distroTrait(schema, "format", true)
	if err != nil {
		return err
	}
	distroSSHUnits, err := distroTrait(schema, "ssh_unit", true)
	if err != nil {
		return err
	}
	// ovmf_family is OPTIONAL on #DistroTrait, so ids that declare none are absent
	// from the table rather than an error — that absence IS the all-families fallback.
	distroOvmfFamilies, err := distroTrait(schema, "ovmf_family", false)
	if err != nil {
		return err
	}
	distroIDs := make([]string, 0, len(distroFormats))
	for id := range distroFormats {
		distroIDs = append(distroIDs, id)
	}
	sort.Strings(distroIDs)
	directives, err := fieldLabels(schema, "#NodeDoc")
	if err != nil {
		return err
	}
	stepKeywords, err := stepKeywordLabels(schema)
	if err != nil {
		return err
	}
	protocolVerbs, err := fieldLabels(schema, "#ProtocolVerbAlt")
	if err != nil {
		return err
	}
	contexts, err := enumValues(schema, "#Context")
	if err != nil {
		return err
	}
	// engineNames / engineRunModes — the engine vocabularies, so the engine
	// word list and run-mode list have ONE source (CUE) rather than a Go switch
	// or switch-case list. EngineBinary / ValidateEngine / ValidateRunMode
	// consult these.
	engineNames, err := enumValues(schema, "#EngineName")
	if err != nil {
		return err
	}
	// engineBinaries — the engine word → CLI binary mapping. containerd is driven
	// through nerdctl, so the word is not the binary; the map is the ONE source
	// both the capability table and the exec layer read.
	engineBinaries, err := strMapDef(schema, "#EngineBinaries")
	if err != nil {
		return err
	}
	engineRunModes, err := enumValues(schema, "#EngineRunMode")
	if err != nil {
		return err
	}
	engineUnitRunModes, err := listValues(schema, "#EngineUnitRunModes")
	if err != nil {
		return err
	}
	// rootfulModes — the rootful-launch vocabulary, so a resolver validates
	// engine.rootful / CHARLY_ENGINE_ROOTFUL / the per-deploy rootful: against
	// the schema rather than a hand-listed word set.
	rootfulModes, err := enumValues(schema, "#RootfulMode")
	if err != nil {
		return err
	}
	// vmBackends — the VM-backend PROVIDER words (no `auto` selector), so a
	// resolver validates --backend / CHARLY_VM_BACKEND / vm.backend without
	// literals. #VmBackend itself keeps `auto` as its resolution default.
	vmBackends, err := enumValues(schema, "#VmBackendName")
	if err != nil {
		return err
	}
	kindValues, err := kindValueDefs(schema)
	if err != nil {
		return err
	}

	// fieldCovers — the schema's @covers markings (S9, D-DEF-6): each named-entry map's
	// entry default expands over the declarations its marking names. The resolver reads this
	// table, so the expansion is schema data and core names no capability word (D-CORE-2).
	fieldCovers, err := coverTable(schema)
	if err != nil {
		return err
	}

	// fieldDefaults — the schema's own step of the defaults chain (D-DEF-3, its last step): each
	// node-form field's CUE default. The linker merges this table under every other step, so a
	// default the schema declares reaches the resolution, and core names no field word (D-CORE-2).
	fieldDefaults, err := defaultTable(schema)
	if err != nil {
		return err
	}

	code := renderVocab(vocabSets{
		kinds:               kinds,
		resourceKinds:       resourceKinds,
		providerClasses:     providerClasses,
		capabilityTypes:     capabilityTypes,
		methodPermits:       methodPermits,
		storePermits:        storePermits,
		drivers:             drivers,
		pipelineClassRoutes: pipelineClassRoutes,
		distroIDs:           distroIDs,
		distroFormats:       distroFormats,
		distroSSHUnits:      distroSSHUnits,
		distroOvmfFamilies:  distroOvmfFamilies,
		directives:          directives,
		stepKeywords:        stepKeywords,
		protocolVerbs:       protocolVerbs,
		contexts:            contexts,
		kindValueDefs:       kindValues,
		engineNames:         engineNames,
		engineBinaries:      engineBinaries,
		engineRunModes:      engineRunModes,
		engineUnitRunModes:  engineUnitRunModes,
		rootfulModes:        rootfulModes,
		vmBackends:          vmBackends,
		fieldCovers:         fieldCovers,
		fieldDefaults:       fieldDefaults,
	})
	formatted, err := format.Source([]byte(code))
	if err != nil {
		return fmt.Errorf("gofmt generated vocab: %w\n%s", err, code)
	}
	return os.WriteFile(out, formatted, 0o644)
}

// nodeDiscriminators returns the kind keywords — the concrete discriminator key
// of each arm of the #Node disjunction (box / candy / deploy / …), sorted.
func nodeDiscriminators(schema cue.Value) ([]string, error) {
	node := schema.LookupPath(cue.ParsePath("#Node"))
	if node.Err() != nil {
		return nil, fmt.Errorf("#Node not found: %w", node.Err())
	}
	// #Node is USUALLY a disjunction of per-kind arms (Expr → OrOp + the arms). When only
	// ONE core kind arm remains (C2-substrate reduced #Node to just #CandyArm), Expr is NOT an
	// OrOp, so treat the node ITSELF as the single arm — its regular fields are the (one)
	// discriminator. Without this, a single-arm #Node yields an EMPTY KindWords.
	op, args := node.Expr()
	if op != cue.OrOp {
		args = []cue.Value{node}
	}
	seen := map[string]bool{}
	for _, arm := range args {
		it, err := arm.Fields(cue.Optional(true), cue.Definitions(false))
		if err != nil {
			continue // a non-struct arm has no discriminator
		}
		for it.Next() {
			seen[it.Selector().Unquoted()] = true
		}
	}
	return sortedKeys(seen), nil
}

// kindValueDefs reads the word→value-def map the host uses to closedness-gate a
// substrate/candy node's authored VALUE (validateKindValueCUE) from the `#KindValueDefs`
// table (node.cue) — the single source (clause D of the kernel/plugin boundary law). Adding a
// value-gated kind is one row there. Each row must name a def that exists in the schema; a row
// naming a missing def fails generation rather than gating against nothing.
//
// It is never derived from the `#<X>Value` def NAME: DESIGN.cue's host protocol names #StoreValue,
// which a name-only derivation registered as a kind called "store".
func kindValueDefs(schema cue.Value) (map[string]string, error) {
	table := schema.LookupPath(cue.ParsePath("#KindValueDefs"))
	if !table.Exists() {
		return nil, fmt.Errorf("#KindValueDefs not found — the host value gate would be empty")
	}
	it, err := table.Fields()
	if err != nil {
		return nil, fmt.Errorf("iterate #KindValueDefs: %w", err)
	}
	out := map[string]string{}
	for it.Next() {
		def, err := it.Value().String()
		if err != nil {
			return nil, fmt.Errorf("#KindValueDefs.%s: %w", it.Selector().Unquoted(), err)
		}
		if v := schema.LookupPath(cue.ParsePath(def)); !v.Exists() {
			return nil, fmt.Errorf("#KindValueDefs.%s names %s, which the schema does not define", it.Selector().Unquoted(), def)
		}
		out[it.Selector().Unquoted()] = def
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("#KindValueDefs is empty — the host value gate would be empty")
	}
	return out, nil
}

// defaultTable collects the schema's own step of the defaults chain (D-DEF-3): the CUE default of
// each field of #NodeDefault, the node form every step of the chain shares, as JSON. A field with
// no default has no row; a default that does not marshal fails the generation.
func defaultTable(schema cue.Value) (map[string]string, error) {
	node := schema.LookupPath(cue.ParsePath("#NodeDefault"))
	if !node.Exists() {
		return nil, fmt.Errorf("#NodeDefault not found in the schema (D-DEF-2)")
	}
	fields, err := node.Fields(cue.Optional(true))
	if err != nil {
		return nil, fmt.Errorf("#NodeDefault fields: %w", err)
	}
	out := map[string]string{}
	for fields.Next() {
		d, ok := fields.Value().Default()
		if !ok {
			continue
		}
		j, err := d.MarshalJSON()
		if err != nil {
			return nil, fmt.Errorf("#NodeDefault.%s: its default does not marshal: %w", fields.Selector().Unquoted(), err)
		}
		out[fields.Selector().Unquoted()] = string(j)
	}
	return out, nil
}

// coverTable collects the schema's @covers markings (S9, D-DEF-6): every struct
// definition's fields that carry one, keyed by field label. The same label marked
// identically on more than one def (an embedded def and the def that embeds it) is
// one row; the same label marked differently is a schema defect, not a precedence
// question.
func coverTable(schema cue.Value) (map[string]fieldCover, error) {
	out := map[string]fieldCover{}
	defs, err := schema.Fields(cue.Definitions(true), cue.Optional(true))
	if err != nil {
		return nil, fmt.Errorf("schema fields: %w", err)
	}
	for defs.Next() {
		def := defs.Value()
		if def.Kind()&cue.StructKind == 0 {
			continue
		}
		fields, err := def.Fields(cue.Optional(true), cue.Definitions(false))
		if err != nil {
			continue // a non-struct arm carries no fields to mark
		}
		for fields.Next() {
			attr := fields.Value().Attribute("covers")
			if attr.Err() != nil || attr.NumArgs() == 0 {
				continue
			}
			kind, name := attr.Arg(0)
			if kind == "" || name == "" {
				return nil, fmt.Errorf("%s.%s: @covers needs <kind>=<name> (got %q)",
					defs.Selector().Unquoted(), fields.Selector().Unquoted(), attr.Contents())
			}
			field := fields.Selector().Unquoted()
			cover := fieldCover{kind: kind, name: name}
			if prev, ok := out[field]; ok && prev != cover {
				return nil, fmt.Errorf("%s: @covers(%s=%s) conflicts with @covers(%s=%s) on another map",
					field, prev.kind, prev.name, kind, name)
			}
			out[field] = cover
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no @covers marking found in the schema (S9, D-DEF-6): the cover table would be empty")
	}
	return out, nil
}

// fieldLabels returns the sorted regular (non-pattern) field labels of a struct
// def — used for #StepAlt (intents) and #NodeDoc (directives).
func fieldLabels(schema cue.Value, def string) ([]string, error) {
	v := schema.LookupPath(cue.ParsePath(def))
	if v.Err() != nil {
		return nil, fmt.Errorf("%s not found: %w", def, v.Err())
	}
	it, err := v.Fields(cue.Optional(true), cue.Definitions(false))
	if err != nil {
		return nil, fmt.Errorf("%s fields: %w", def, err)
	}
	seen := map[string]bool{}
	for it.Next() {
		seen[it.Selector().Unquoted()] = true
	}
	return sortedKeys(seen), nil
}

// stepKeywordLabels returns the step intent keywords: the arm names of #StepAlt (D-VERB-5).
func stepKeywordLabels(schema cue.Value) ([]string, error) {
	return fieldLabels(schema, "#StepAlt")
}

// enumValues returns the string-literal arms of a pure string-disjunction def
// (#CdpMethod / #Context / …), in CUE source order (NOT sorted — the source order
// is the meaningful order for an enum).
func enumValues(schema cue.Value, def string) ([]string, error) {
	v := schema.LookupPath(cue.ParsePath(def))
	if v.Err() != nil {
		return nil, fmt.Errorf("%s not found: %w", def, v.Err())
	}
	_, args := v.Expr()
	if len(args) == 0 {
		// A single-value "enum" is a plain string literal (no disjunction).
		if s, err := v.String(); err == nil {
			return []string{s}, nil
		}
		return nil, fmt.Errorf("%s is not a string enum", def)
	}
	out := make([]string, 0, len(args))
	for _, a := range args {
		s, err := a.String()
		if err != nil {
			return nil, fmt.Errorf("%s arm is not a string literal: %w", def, err)
		}
		out = append(out, s)
	}
	return out, nil
}

// listValues returns the string-literal elements of a CUE LIST def
// (#ProviderClassNames / #ProviderClassNames-style vocab, in source order). Distinct from
// enumValues (a disjunction): a list is the natural shape for a vocabulary emitted as a Go
// slice with NO disjunction semantics.
func listValues(schema cue.Value, def string) ([]string, error) {
	v := schema.LookupPath(tablePath(def))
	if v.Err() != nil {
		return nil, fmt.Errorf("%s not found: %w", def, v.Err())
	}
	return stringList(v, def)
}

// tablePath is the path of a top-level field, a hidden one included, which ParsePath does not take.
func tablePath(name string) cue.Path {
	if strings.HasPrefix(name, "_") {
		return cue.MakePath(cue.Hid(name, ":spec"))
	}
	return cue.ParsePath(name)
}

// permitTable returns who may ask core for each row of a table that states it (`permit`, D-ROLE-7).
// A row that states nobody is absent: core alone calls it.
func permitTable(schema cue.Value, table string) (map[string][]string, error) {
	v := schema.LookupPath(tablePath(table))
	it, err := v.Fields()
	if err != nil {
		return nil, fmt.Errorf("%s is not a table: %w", table, err)
	}
	out := map[string][]string{}
	for it.Next() {
		row := it.Selector().Unquoted()
		words, err := stringList(it.Value().LookupPath(cue.ParsePath("permit")), table+"."+row+".permit")
		if err != nil {
			return nil, err
		}
		if len(words) > 0 {
			out[row] = words
		}
	}
	return out, nil
}

// driverTable returns every row of the driver table as the Go literal of its DriverRow, by driver word. It
// reads the fields a row states, so a field that leaves #DriverRow leaves the literals without an edit here.
func driverTable(schema cue.Value) (map[string]string, error) {
	it, err := schema.LookupPath(tablePath("_driver")).Fields()
	if err != nil {
		return nil, fmt.Errorf("_driver is not a table: %w", err)
	}
	out := map[string]string{}
	for it.Next() {
		word := it.Selector().Unquoted()
		row, err := driverRow(it.Value(), "_driver."+word)
		if err != nil {
			return nil, err
		}
		out[word] = row
	}
	return out, nil
}

// driverRow is one row as a Go composite literal of its stated fields, in the order the row states them.
func driverRow(row cue.Value, at string) (string, error) {
	fields, err := row.Fields()
	if err != nil {
		return "", fmt.Errorf("%s is not a row: %w", at, err)
	}
	var parts []string
	for fields.Next() {
		label := fields.Selector().Unquoted()
		literal, err := rowValue(fields.Value(), label, at+"."+label)
		if err != nil {
			return "", err
		}
		parts = append(parts, goFieldName(label)+": "+literal)
	}
	return "{" + strings.Join(parts, ", ") + "}", nil
}

// rowValue is the literal of one field: a string, a list of strings or a map of strings.
func rowValue(v cue.Value, label, at string) (string, error) {
	switch v.IncompleteKind() {
	case cue.StringKind:
		s, err := v.String()
		if err != nil {
			return "", fmt.Errorf("%s is not a string: %w", at, err)
		}
		return strconv.Quote(s), nil
	case cue.ListKind:
		words, err := stringList(v, at)
		if err != nil {
			return "", err
		}
		for i := range words {
			words[i] = strconv.Quote(words[i])
		}
		elem := "string"
		if label == "outbound" {
			elem = "OutboundWord"
		}
		return "[]" + elem + "{" + strings.Join(words, ", ") + "}", nil
	case cue.StructKind:
		pairs, err := v.Fields()
		if err != nil {
			return "", fmt.Errorf("%s is not a map: %w", at, err)
		}
		var entries []string
		for pairs.Next() {
			s, err := pairs.Value().String()
			if err != nil {
				return "", fmt.Errorf("%s holds no string: %w", at, err)
			}
			entries = append(entries, strconv.Quote(pairs.Selector().Unquoted())+": "+strconv.Quote(s))
		}
		return "map[string]string{" + strings.Join(entries, ", ") + "}", nil
	}
	return "", fmt.Errorf("%s has the kind %v, which the driver table does not use", at, v.IncompleteKind())
}

// goFieldName is the Go name of a schema field label as the generated types spell it: `network_share` is
// `Network_share`.
func goFieldName(label string) string { return strings.ToUpper(label[:1]) + label[1:] }

// stringList returns the elements of a CUE list of string literals, in source order.
func stringList(v cue.Value, def string) ([]string, error) {
	it, err := v.List()
	if err != nil {
		return nil, fmt.Errorf("%s is not a list: %w", def, err)
	}
	out := make([]string, 0, 11)
	for it.Next() {
		s, err := it.Value().String()
		if err != nil {
			return nil, fmt.Errorf("%s element is not a string literal: %w", def, err)
		}
		out = append(out, s)
	}
	return out, nil
}

// strMapDef returns a def's string-valued fields as a map (the #PipelineClassRoutes
// precedent): the def is a CLOSED struct whose every field is a concrete string, so the
// table is DATA the Go side reads rather than a hand-maintained copy (R3). Distinct from
// listValues (a list) and enumValues (a disjunction) — a keyed table is its own shape.
func strMapDef(schema cue.Value, def string) (map[string]string, error) {
	v := schema.LookupPath(cue.ParsePath(def))
	if v.Err() != nil {
		return nil, fmt.Errorf("%s not found: %w", def, v.Err())
	}
	it, err := v.Fields(cue.All())
	if err != nil {
		return nil, fmt.Errorf("%s is not a struct: %w", def, err)
	}
	out := make(map[string]string)
	for it.Next() {
		// Unquoted(): a class word like "agent-runtime" is an unquoted string literal in
		// CUE and is written quoted in the table, so Selector().String() would key the map
		// on `"agent-runtime"` and never match ProviderClasses.
		key := it.Selector().Unquoted()
		s, err := it.Value().String()
		if err != nil {
			return nil, fmt.Errorf("%s.%s is not a string literal: %w", def, key, err)
		}
		out[key] = s
	}
	return out, nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// vocabSets gathers every CUE-derived word list renderVocab emits.
type vocabSets struct {
	kinds               []string
	resourceKinds       []string
	providerClasses     []string
	pipelineClassRoutes map[string]string
	drivers             map[string]string
	distroIDs           []string
	distroFormats       map[string]string
	distroSSHUnits      map[string]string
	distroOvmfFamilies  map[string]string
	directives          []string
	stepKeywords        []string
	protocolVerbs       []string
	contexts            []string
	kindValueDefs       map[string]string
	engineNames         []string
	engineBinaries      map[string]string
	engineRunModes      []string
	engineUnitRunModes  []string
	rootfulModes        []string
	vmBackends          []string
	capabilityTypes     []string
	methodPermits       map[string][]string
	storePermits        map[string][]string
	fieldCovers         map[string]fieldCover
	fieldDefaults       map[string]string
}

// fieldCover is one named-entry map's @covers marking (S9, D-DEF-6): the declaration
// kind and the declaration name the map's entry default expands over.
type fieldCover struct {
	kind string
	name string
}

func renderVocab(s vocabSets) string {
	var b bytes.Buffer
	b.WriteString("// Code generated by `charly task cue-gen` (schemagen); DO NOT EDIT.\n")
	b.WriteString("//\n")
	b.WriteString("// The single-source vocabulary, derived from schema/*.cue. These are\n")
	b.WriteString("// the SAME word lists the runtime validates against — never hand-maintain a\n")
	b.WriteString("// parallel copy; regenerate with `charly task cue-gen`.\n\n")
	b.WriteString("package spec\n\n")

	writeStrSlice(&b, "KindWords", "the reserved kind keywords (the #Node disjunction discriminators).", s.kinds)
	writeStrSlice(&b, "ResourceKinds", "the DEPLOYABLE subset of the kind keywords — the kinds whose #Node arm nests a sub-ENTITY (resource) child (#ResourceKind).", s.resourceKinds)
	writeStrMap(&b, "PipelineClassRoutes", "the class→route table (#PipelineClassRoutes) — how EVERY provider class is reached from inside a workflow. spec's own TestPipelineClassCoverage (spec/pipeline_test.go) iterates ProviderClasses and fails when a class has no row here — and when a row names a class that is not in the vocabulary — so adding a provider class forces the workflow route to be decided. DERIVED from the CUE def, never a hand-maintained copy.", s.pipelineClassRoutes)
	writeStrSlice(&b, "ProviderClasses", "the CLOSED provider-class vocabulary (#ProviderClassNames) — the classes a `plugin.providers:` capability may name. The consumers of this contract (charly core, plugin-box) derive their class sets from it. The #ProviderClassPattern regex owns only the class SYNTAX and does not derive from this list.", s.providerClasses)
	writeStrSlice(&b, "CapabilityTypes", "the CLOSED capability-type vocabulary (_capabilityWord) — the types a need, a use or a provide may name; derived from the schema's one capability table.", s.capabilityTypes)
	writeStrListMap(&b, "MethodPermits", "who may ask core for each method (`permit` of the method table, D-ROLE-7). A method with no entry core alone calls; `get`, `put`, `list` and `delete` have none here, because StorePermits has theirs.", s.methodPermits)
	writeStrListMap(&b, "StorePermits", "who may `get`, `put`, `list` and `delete` in each store that has the method (`permit` of the store table, D-ROLE-7).", s.storePermits)
	writeStrSlice(&b, "DocDirectives", "the reserved document directives (#NodeDoc top-level keys).", s.directives)
	writeStrSlice(&b, "DistroIDs", "the CLOSED guest-distro id vocabulary, derived from #Distros' own keys (schema/distro_vocab.cue).", s.distroIDs)
	writeStrMap(&b, "DistroFormats", "each distro id's native package format (#Distros[id].format). The SINGLE table — hostenv.FormatForDistroID reads it; there is no hand-written Go copy.", s.distroFormats)
	writeStrMap(&b, "DistroSSHUnits", "each distro id's OpenSSH service name (#Distros[id].ssh_unit) — `ssh` on Debian-family, `sshd` elsewhere. Replaces a hardcoded Go switch.", s.distroSSHUnits)
	writeStrMap(&b, "DistroOvmfFamilies", "each distro id's OVMF firmware family (#Distros[id].ovmf_family), for the ids that declare one. Replaces the hand-maintained ovmf_distro_aliases: map that was kept in two byte-identical copies. An id with no entry keeps the all-families fallback.", s.distroOvmfFamilies)
	writeStrSlice(&b, "StepKeywords", "the plan-step intent keywords (#StepAlt arms).", s.stepKeywords)
	writeStrSlice(&b, "ProtocolVerbs", "the verbs that observe a realized deployment only (#ProtocolVerbAlt, D-VERB-7).", s.protocolVerbs)
	writeStrSlice(&b, "ContextWords", "the plan-step execution contexts (#Context).", s.contexts)
	writeStrMap(&b, "KindValueDefs", "the word→#<Kind>Value CUE-def map the host uses to closedness-gate a substrate/candy node's authored VALUE (validateKindValueCUE). READ from the #KindValueDefs table (node.cue; never from the def name alone: DESIGN's host protocol names #StoreValue), so a new value-gated kind is one table row.", s.kindValueDefs)
	writeStrSlice(&b, "EngineNames", "the CLOSED container-engine vocabulary (#EngineName) — podman/docker/containerd. The authored candy.engine/deploy.engine union and IsEngineName derive from it; EngineBinary/EngineCapabilityFor answer from the capability table keyed by these same words. Adding an engine is one edit to #EngineName plus one table row, then charly task cue-gen.", s.engineNames)
	writeStrMap(&b, "EngineBinaries", "the engine WORD → CLI BINARY mapping (#EngineBinaries) — containerd is driven through nerdctl, so the engine word is not the binary. container.engineCapabilities and exec's jump read this ONE table; it lives in the contract module so neither package needs to import the other.", s.engineBinaries)
	writeStrSlice(&b, "EngineRunModes", "the CLOSED engine run-mode vocabulary (#EngineRunMode) — quadlet/systemd-unit/direct. IsRunMode and ValidateRunMode derive from it; the per-engine mode mapping is container.EngineCapabilityFor.", s.engineRunModes)
	writeStrSlice(&b, "EngineUnitRunModeWords", "the SUBSET of EngineRunModes supervised by a generated unit file (#EngineUnitRunModes) — quadlet/systemd-unit, not direct. container.IsUnitRunMode reads it, so the unit-capability question is a data fact, never a hand-listed pair.", s.engineUnitRunModes)
	writeStrSlice(&b, "RootfulModes", "the CLOSED rootful-launch vocabulary (#RootfulMode) — auto/machine/sudo/native, shared by engine.rootful, CHARLY_ENGINE_ROOTFUL and the per-deploy rootful: selector. A resolver validates a flag/env/settings value against it instead of carrying literals.", s.rootfulModes)
	writeStrSlice(&b, "VmBackends", "the CLOSED VM-backend PROVIDER vocabulary (#VmBackendName) — libvirt/qemu/krun, excluding the auto resolution selector that #VmBackend adds as its default. A resolver validates --backend / CHARLY_VM_BACKEND / vm.backend against it instead of carrying literals.", s.vmBackends)
	writeDrivers(&b, s.drivers)
	writeFieldCovers(&b, s.fieldCovers)
	writeStrMap(&b, "FieldDefaults", "the schema's own step of the defaults chain (DESIGN §14.5, D-DEF-3): each #NodeDefault field's CUE default, keyed by field label, its value the default as JSON. The one resolver merges it under every other step, so the default is schema data and core names no field word (D-CORE-2).", s.fieldDefaults)
	return b.String()
}

func writeStrSlice(b *bytes.Buffer, name, doc string, vals []string) {
	fmt.Fprintf(b, "// %s is %s\n", name, doc)
	fmt.Fprintf(b, "var %s = []string{\n", name)
	for _, v := range vals {
		fmt.Fprintf(b, "\t%q,\n", v)
	}
	b.WriteString("}\n\n")
}

func writeStrMap(b *bytes.Buffer, name, doc string, m map[string]string) {
	fmt.Fprintf(b, "// %s is %s\n", name, doc)
	fmt.Fprintf(b, "var %s = map[string]string{\n", name)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(b, "\t%q: %q,\n", k, m[k])
	}
	b.WriteString("}\n\n")
}

func writeStrListMap(b *bytes.Buffer, name, doc string, m map[string][]string) {
	fmt.Fprintf(b, "// %s is %s\n", name, doc)
	fmt.Fprintf(b, "var %s = map[string][]string{\n", name)
	for _, k := range slices.Sorted(maps.Keys(m)) {
		fmt.Fprintf(b, "\t%q: {", k)
		for _, v := range m[k] {
			fmt.Fprintf(b, "%q, ", v)
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n\n")
}

// writeFieldCovers emits the cover table (S9, D-DEF-6): each named-entry map's field
// label to the declaration kind and name its entry default expands over. The resolver
// reads it as DATA, so core names no capability word (D-CORE-2).
func writeFieldCovers(b *bytes.Buffer, covers map[string]fieldCover) {
	fmt.Fprintf(b, "// FieldCovers is %s\n",
		"the schema's @covers markings (S9, D-DEF-6): each named-entry map's field label and the declaration kind and name its entry default expands over. The one resolver reads this table, so the expansion is schema data and core names no capability word (D-CORE-2).")
	b.WriteString("var FieldCovers = map[string]FieldCover{\n")
	keys := make([]string, 0, len(covers))
	for k := range covers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(b, "\t%q: {Kind: %q, Name: %q},\n", k, covers[k].kind, covers[k].name)
	}
	b.WriteString("}\n\n")
}

// writeDrivers emits `spec.Drivers`, the driver table (§17.6, D-DRV-3), one `DriverRow` per driver word.
func writeDrivers(b *bytes.Buffer, rows map[string]string) {
	b.WriteString("// Drivers is the driver table (DESIGN §17.6, D-DRV-3): each driver word's row. A driver plugin reads its row\n// here.\n")
	b.WriteString("var Drivers = map[string]DriverRow{\n")
	words := make([]string, 0, len(rows))
	for word := range rows {
		words = append(words, word)
	}
	sort.Strings(words)
	for _, word := range words {
		fmt.Fprintf(b, "\t%q: %s,\n", word, rows[word])
	}
	b.WriteString("}\n\n")
}

// ----------------------------------------------------------------------------
// version mode — REMOVED
//
// The former `-mode=version` emitted spec/version_gen.go with the schema HEAD /
// migration-floor consts read from schema/version.cue. Both the CUE defs and this
// generator mode are deleted by the schema-versioning removal cutover: there is no
// authored-schema version to emit. CalVer remains a REAL identity (the binary's
// stamped build version + git release/candy tags) but it is never a generated
// schema constant.
// ----------------------------------------------------------------------------

// distroTrait harvests one trait field across every #Distros entry, so the id space and
// each of its traits come from ONE CUE struct rather than parallel hand-written tables.
// distroTrait collects one #DistroTrait field across every distro id.
//
// required distinguishes the two kinds of trait the vocabulary has. format and
// ssh_unit are declared by EVERY id, so a missing one is a vocabulary bug and fails
// generation. ovmf_family is optional, and its ABSENCE is meaningful: an id with no
// family stays on the all-families OVMF fallback rather than being pinned to a layout
// nobody verified. Erroring there would force a guess for archarm.
func distroTrait(schema cue.Value, field string, required bool) (map[string]string, error) {
	distros := schema.LookupPath(cue.ParsePath("#Distros"))
	if err := distros.Err(); err != nil {
		return nil, fmt.Errorf("lookup #Distros: %w", err)
	}
	it, err := distros.Fields()
	if err != nil {
		return nil, fmt.Errorf("iterate #Distros: %w", err)
	}
	out := map[string]string{}
	for it.Next() {
		id := it.Selector().Unquoted()
		if id == "" {
			id = it.Selector().String()
		}
		v := it.Value().LookupPath(cue.ParsePath(field))
		if !v.Exists() && !required {
			continue
		}
		sv, err := v.String()
		if err != nil {
			return nil, fmt.Errorf("#Distros.%s.%s: %w", id, field, err)
		}
		out[id] = sv
	}
	// Only a REQUIRED trait proves #Distros was populated at all; an optional one may
	// legitimately be empty, so it cannot carry that check.
	if required && len(out) == 0 {
		return nil, fmt.Errorf("#Distros is empty — every distro-trait table would generate empty")
	}
	return out, nil
}
