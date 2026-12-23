package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var updateTypes = flag.Bool("update-types", false, "rewrite the committed types")

const publishedSchemas = "../../docs/schema/fathom-lang"

func TestTypesCommittedCopiesMatchSchemas(t *testing.T) {
	ts, py, err := GenerateTypes(publishedSchemas)
	if err != nil {
		t.Fatal(err)
	}
	for file, got := range map[string][]byte{tsTypesFile: ts, pyTypesFile: py} {
		path := filepath.Join("types", file)
		if *updateTypes {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale: go test ./cmd/langdist -run Types -update-types", path)
		}
	}
}

func TestTypesNameEverySchemaAndNeverAny(t *testing.T) {
	ts, py, err := GenerateTypes(publishedSchemas)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(publishedSchemas, "*"+schemaSuffix))
	if err != nil || len(paths) == 0 {
		t.Fatal("no schemas", err)
	}
	for _, p := range paths {
		var name string
		for _, part := range strings.Split(strings.TrimSuffix(filepath.Base(p), schemaSuffix), "-") {
			name += strings.ToUpper(part[:1]) + part[1:]
		}
		if !regexp.MustCompile(`(?m)^export (type|interface) ` + name + `\b`).Match(ts) {
			t.Errorf("no TypeScript type %s", name)
		}
		if !regexp.MustCompile(`(?m)^` + name + `\b`).Match(py) {
			t.Errorf("no Python type %s", name)
		}
	}
	if regexp.MustCompile(`(?m)[:=|<(\[] *any\b`).Match(ts) || regexp.MustCompile(`\bAny\b`).Match(py) {
		t.Error("the output holds any")
	}
}

const seed = `{"type":"object","required":["a"],"additionalProperties":false,"properties":{
"a":{"enum":["x",1]},"from":{"type":["string","null"]},"no":false,
"kind":{"const":true}},
"if":{"properties":{"a":{"const":"x"}}},"then":{"required":["from"]}}`

func seeded(t *testing.T, schema string) (string, string, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a-b"+schemaSuffix), []byte(schema), 0o644); err != nil {
		t.Fatal(err)
	}
	ts, py, err := GenerateTypes(dir)
	return string(ts), string(py), err
}

func TestTypesSeededShapes(t *testing.T) {
	ts, py, err := seeded(t, seed)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"export interface AB {", `"a": "x" | 1;`, `"from"?: string | null;`, `"no"?: never;`, `"kind"?: true;`,
		`// Narrowed: if {"properties":{"a":{"const":"x"}}} then {"required":["from"]}`,
	} {
		if !strings.Contains(ts, want) {
			t.Errorf("TypeScript lacks %s\n%s", want, ts)
		}
	}
	for _, want := range []string{
		`AB = TypedDict("AB", {`, `"a": Literal["x", 1],`, `"from": NotRequired[Union[str, None]],`,
		`# Never present: "no"`, `"kind": NotRequired[Literal[True]],`, "# Narrowed: if ",
	} {
		if !strings.Contains(py, want) {
			t.Errorf("Python lacks %s\n%s", want, py)
		}
	}
}

func TestTypesSeededChangesShow(t *testing.T) {
	ts, py, err := seeded(t, seed)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"new required field": {`"required":["a"]`, `"required":["a","from"]`},
		"new enum member":    {`["x",1]`, `["x",1,"y"]`},
	} {
		gotTS, gotPy, err := seeded(t, strings.Replace(seed, change[0], change[1], 1))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if gotTS == ts || gotPy == py {
			t.Errorf("%s does not change the output", name)
		}
	}
}

func TestTypesStopOnWhatTheyDoNotKnow(t *testing.T) {
	for name, c := range map[string][3]string{
		"keyword":             {`"enum":["x",1]`, `"format":"x"`, `a-b.schema.json #/properties/a: unknown keyword "format"`},
		"keyword under if":    {`"const":"x"`, `"contains":{}`, `#/if/properties/a: unknown keyword "contains"`},
		"no type":             {`"enum":["x",1]`, `"description":"d"`, `#/properties/a: no type`},
		"unknown type name":   {`["string","null"]`, `"text"`, `unknown type "text"`},
		"undeclared required": {`"required":["a"]`, `"required":["z"]`, `required field "z"`},
	} {
		_, _, err := seeded(t, strings.Replace(seed, c[0], c[1], 1))
		if err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s: error %v, want %s", name, err, c[2])
		}
	}
}

func TestTypesShipInWheelAndNPM(t *testing.T) {
	opts := wheelOpts(t)
	wheels, err := BuildWheels(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range wheels {
		files := readWheel(t, filepath.Join(opts.OutDir, name))
		mod, ok := files["fathom_lang/"+pyTypesFile]
		if !ok || !bytes.Equal(memberBytes(t, mod), []byte(pyTypes)) || files["fathom_lang/py.typed"] == nil {
			t.Errorf("%s: types or py.typed missing", name)
		}
	}
	tarballs, err := BuildNPMPackages(opts, npmTestName)
	if err != nil {
		t.Fatal(err)
	}
	files := readTarball(t, filepath.Join(opts.OutDir, npmTarballName(npmTestName, npmTestVersion)))
	if len(tarballs) == 0 || files["package/"+tsTypesFile].mode == 0 || files["package/README.md"].mode == 0 {
		t.Error("main npm package lacks the types or the readme")
	}
	if m := npmManifestOf(t, files); m["types"] != tsTypesFile {
		t.Errorf("manifest types = %v", m["types"])
	}
}
