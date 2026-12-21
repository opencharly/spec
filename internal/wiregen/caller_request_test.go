package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/load"
)

// The fixture projects the caller-request rows in D-ROLE-7.
func TestSignedCallerRequest(t *testing.T) {
	b, err := os.ReadFile("testdata/caller_requests.json")
	if err != nil {
		t.Fatal(err)
	}
	var signed map[string]map[string]any
	if err = json.Unmarshal(b, &signed); err != nil {
		t.Fatal(err)
	}
	path, err := filepath.Abs("../../protocol/schema")
	if err != nil {
		t.Fatal(err)
	}
	ctx := cuecontext.New()
	v := ctx.BuildInstance(load.Instances([]string{"."}, &load.Config{Dir: path})[0])
	if err = v.Validate(); err != nil {
		t.Fatal(err)
	}
	contract := v.LookupPath(cue.ParsePath("#CallerRequest"))
	if !contract.Exists() {
		t.Fatal("missing caller request contract")
	}
	check := func(t *testing.T, payload map[string]any, valid bool) {
		t.Helper()
		err := contract.Unify(ctx.Encode(payload)).Validate(cue.Concrete(true))
		if (err == nil) != valid {
			t.Fatalf("valid=%t: %v", valid, err)
		}
	}
	header := map[string]any{"call_id": "0123456789abcdef0123456789abcdef", "key": "kind:pod", "project": "sha256:0000000000000000000000000000000000000000000000000000000000000000", "deadline": "60s"}
	table, err := filepath.Abs("../../schema")
	if err != nil {
		t.Fatal(err)
	}
	contractSchema := ctx.BuildInstance(load.Instances([]string{"."}, &load.Config{Dir: table})[0])
	callers := contractSchema.LookupPath(cue.ParsePath("callerRequest"))
	rows, err := contractSchema.LookupPath(cue.ParsePath("methodTable")).Fields()
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for rows.Next() {
		word := rows.Selector().Unquoted()
		sample, expected := signed[word]
		if callers.LookupPath(cue.ParsePath(word)).Exists() != expected {
			t.Errorf("%s caller binding mismatch", word)
		}
		if expected {
			seen++
		} else {
			sample = map[string]any{}
		}
		t.Run(word, func(t *testing.T) { check(t, map[string]any{"header": header, word: sample}, expected) })
	}
	if seen != len(signed) {
		t.Fatalf("tested %d signed methods, want %d", seen, len(signed))
	}
	for name, request := range map[string]map[string]any{
		"missing-header":   {"build": signed["build"]},
		"extra-field":      {"header": header, "build": signed["build"], "unexpected": true},
		"missing-method":   {"header": header},
		"two-methods":      {"header": header, "build": signed["build"], "status": signed["status"]},
		"missing-form":     {"header": header, "build": map[string]any{"identity": "pod.web"}},
		"missing-identity": {"header": header, "build": map[string]any{"form": "image"}},
		"unknown-form":     {"header": header, "build": map[string]any{"identity": "pod.web", "form": "tarball"}},
		"provider-only":    {"header": header, "build": map[string]any{"identity": "pod.web", "form": "image", "provider": "bubblewrap"}},
		"provider-ir":      {"header": header, "build": map[string]any{"identity": "pod.web", "form": "image", "ir": []any{}}},
		"legacy-envelope":  {"header": header, "build": map[string]any{"boxes": []string{"web"}}},
		"nontarget-state":  {"header": header, "transition": map[string]any{"identity": "pod.web", "to": "paused"}},
	} {
		t.Run(name, func(t *testing.T) { check(t, request, false) })
	}
}
