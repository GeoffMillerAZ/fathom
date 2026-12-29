package main

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

// The catalog includes secondary document modes and companion files. A
// headerless stream keeps each original record. Interchange formats such as
// CycloneDX, DOT, SARIF and the flat dependency-pair export have outside readers.
var nativeDocuments = map[string]string{
	"affected": "affected affected-brief affected-keys", "agent-config": "agent-config", "align": "align", "at": "at",
	"boundaries": "boundaries", "callfit": "callfit", "callkeys": "callkeys", "capabilities": "capabilities",
	"catalog": "catalog-import catalog-diff", "check": "check", "cite": "cite claim-set",
	"closure": "closure closure-brief closure-go-packages", "commands": "commands",
	"contract": "contract contract-catalog", "cycles": "cycles", "delta": "delta delta-graphql delta-cue",
	"deps": "deps deps-tree", "dialects": "dialects", "dossier": "dossier", "envjoin": "envjoin",
	"extract": "extract", "facts": "facts", "gitlab": "gitlab", "ignored": "ignored",
	"interface": "interface interface-diff", "inventory": "inventory", "keys": "keys",
	"links": "links links-brief", "lockfile": "lockfile", "mutants": "mutants", "needs": "needs needs-target",
	"outline": "outline", "owners": "owners", "pathfilters": "pathfilters pathfilters-changed", "paths": "paths",
	"prepare-package-record": "package-record", "receipt": "receipt", "resolve": "resolve", "resources": "resources resources-policies",
	"review": "review review-brief", "rollup": "rollup", "schema": "compat", "segment": "segment",
	"stoppers": "stoppers", "tasks": "tasks", "treedelta": "treedelta", "unused-exports": "unused-exports", "window": "window",
}

func TestEveryNativeOutputCarriesTheEnvelope(t *testing.T) {
	var names, schemas []string
	for verb, docs := range nativeDocuments {
		names = append(names, verb)
		schemas = append(schemas, strings.Fields(docs)...)
	}
	headerless := strings.Fields("annotate bisect find licences mentions occurrences pack roles")
	names = append(names, headerless...)
	names = append(names, strings.Fields("rows sbom serve splice version")...)
	schemas = append(schemas, headerless...)
	schemas = append(schemas, "rows", "archive", "deps-rows", "closure-rows", "serve")
	want := append(dispatchVerbs(readMain(t)), "version")
	for _, v := range registeredVerbs() {
		want = append(want, v.Name)
	}
	for _, c := range []struct {
		name      string
		got, want []string
	}{{"verb", names, want}, {"schema", schemas, schemaNameList()}} {
		slices.Sort(c.got)
		slices.Sort(c.want)
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s catalog differs: classified %v, actual %v", c.name, c.got, c.want)
		}
	}
	for _, args := range [][]string{
		{"capabilities"}, {"dialects"}, {"window", "-in-process", "-root", goldenSrc, "a.go:2"}, {"keys"}, {"agent-config", "-root", goldenSrc}, {"inventory", "-root", goldenSrc},
		{"extract", "-in-process", "-root", goldenSrc, "a.go"}, {"outline", "-in-process", "-format", "json", "-root", goldenSrc, "a.go"},
		{"extract", "-rows", "-in-process", "-root", goldenSrc, "a.go"}, {"deps", "-rows", "-root", goldenSrc, "a.go"},
		{"closure", "-rows", "-root", goldenSrc, "a.go"}, {"find", "-root", goldenSrc, "*"},
	} {
		out, errw, code := runCmd(t, args...)
		if code > 1 || out == "" {
			t.Errorf("%v exit %d: %.190s", args, code, errw)
			continue
		}
		name := args[0]
		rows := slices.Contains(args, "-rows")
		if rows {
			if name == "extract" {
				name = "rows"
			} else {
				name += "-rows"
			}
		}
		if rows || name == "find" {
			for i, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
				checkOutputID(t, name, line, rows && i == 0)
			}
		} else {
			checkOutputID(t, name, out, true)
		}
	}
	// The registered golden invocations cover native documents and streams.
	for _, verb := range slices.Sorted(maps.Keys(verbTests)) {
		for _, g := range verbTests[verb].Goldens {
			if !slices.Contains(strings.Fields(nativeDocuments[verb]), g.Schema) {
				continue
			}
			out, errw, code := runCmd(t, g.Args...)
			if code != 0 {
				t.Errorf("%v exit %d: %.150s", g.Args, code, errw)
				continue
			}
			checkOutputID(t, g.Schema, out, true)
		}
	}
}

func checkOutputID(t *testing.T, name, raw string, want bool) {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	if !want {
		// A symbol row already has a domain tier such as "verified".
		if doc["schema"] != nil || (doc["tier"] != nil && string(doc["row"]) != `"symbol"`) {
			t.Errorf("%s: identity outside the header", name)
		}
		return
	}
	var tier struct {
		Value string `json:"x-tier"`
	}
	b, err := schemaFiles.ReadFile("schemas/" + name + ".schema.json")
	if err != nil || json.Unmarshal(b, &tier) != nil || tier.Value == "" {
		t.Errorf("schema %s has no tier: %v", name, err)
		return
	}
	if string(doc["schema"]) != `"`+name+`"` || string(doc["tier"]) != `"`+tier.Value+`"` {
		t.Errorf("%s: schema=%s tier=%s", name, doc["schema"], doc["tier"])
	}
}

// Reuse the seeded CLI runs for modes that need a real catalog, a local Go
// module, or two source trees. Only native document modes have a catalog id.
// An individual row, external encoding or text report has its own contract.
func checkSeededDocument(t *testing.T, args []string, raw []byte) {
	t.Helper()
	verb := args[0]
	modes := strings.Fields(nativeDocuments[verb])
	if len(modes) == 0 || (verb == "schema" && !slices.Contains(args, "-compat")) {
		return
	}
	if verb == "closure" && slices.Contains(args, "dot") {
		if !strings.Contains(string(raw), "digraph") {
			t.Error("closure -format dot lost Graphviz output")
		}
		return
	}
	if verb == "deps" && (slices.Contains(args, "-export") || slices.Contains(args, "-rows")) ||
		verb == "extract" && slices.Contains(args, "-rows") ||
		verb == "outline" && !slices.Contains(args, "json") {
		return
	}
	var got struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || !slices.Contains(modes, got.Schema) {
		t.Errorf("%s: output schema %q, want one of %v (decode: %v)", verb, got.Schema, modes, err)
		return
	}
	checkOutputID(t, got.Schema, string(raw), true)
	if got.Schema == "catalog-import" || got.Schema == "package-record" || got.Schema == "contract-catalog" {
		if err := validator(t, got.Schema)(raw); err != nil {
			t.Errorf("%s: %v", got.Schema, err)
		}
	}
}
