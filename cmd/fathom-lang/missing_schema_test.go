package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAdditionalOutputSchemas(t *testing.T) {
	cases := map[string]string{
		"boundaries": "rules", "capabilities": "dialects", "catalog-import": "catalog", "contract-catalog": "catalog", "contract": "contract", "delta": "entries", "gitlab": "jobs", "pathfilters": "results", "resources": "files", "resources-policies": "files", "rollup": "units", "treedelta": "tree_digests", "package-record": "provider_module",
	}
	for name, field := range cases {
		t.Run(name, func(t *testing.T) {
			b, err := schemaFiles.ReadFile("schemas/" + name + ".schema.json")
			if err != nil {
				t.Fatal(err)
			}
			var s struct {
				Properties map[string]json.RawMessage `json:"properties"`
				Required   []string                   `json:"required"`
			}
			if err := json.Unmarshal(b, &s); err != nil {
				t.Fatal(err)
			}
			if len(s.Properties[field]) == 0 {
				t.Fatalf("missing property %s", field)
			}
			var p struct {
				Type json.RawMessage `json:"type"`
			}
			if err := json.Unmarshal(s.Properties[field], &p); err != nil || len(p.Type) == 0 {
				t.Fatalf("%s lacks type", field)
			}
			valid := map[string]any{"schema_version": 1}
			for _, key := range s.Required {
				if key == "schema_version" {
					continue
				}
				var property struct {
					Type any `json:"type"`
				}
				if err := json.Unmarshal(s.Properties[key], &property); err != nil {
					t.Fatal(err)
				}
				kind := property.Type
				if variants, ok := kind.([]any); ok {
					kind = variants[0]
				}
				switch kind {
				case "array":
					valid[key] = []any{}
				case "object":
					valid[key] = map[string]any{}
				case "string":
					valid[key] = ""
				case "boolean":
					valid[key] = false
				default:
					t.Fatalf("unexpected type %v", kind)
				}
			}
			b, _ = json.Marshal(valid)
			if err := validator(t, name)(b); err != nil {
				t.Fatalf("valid document rejected: %v", err)
			}
			valid[field] = 42
			b, _ = json.Marshal(valid)
			if err := validator(t, name)(b); err == nil {
				t.Fatalf("%s accepts wrong type", field)
			}
		})
	}
}

func TestAdditionalSchemasAcceptExistingOutput(t *testing.T) {
	for _, c := range []struct{ schema, file string }{
		{"boundaries", "boundaries.json"}, {"resources", "resources.json"},
		{"resources", "resources-values.json"}, {"contract-catalog", "contract-catalog.json"},
		{"contract", "contract-type.json"}, {"delta", "delta.json"},
		{"delta", "delta-markdown.json"}, {"delta", "delta-parameters.json"},
	} {
		t.Run(c.file, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("testdata", "golden", c.file))
			if err != nil {
				t.Fatal(err)
			}
			if err := validator(t, c.schema)(b); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAdditionalSchemasAcceptLiveOutputs(t *testing.T) {
	root := writeTree(t, map[string]string{"p.json": `{"Statement":[]}`, ".gitlab-ci.yml": "build:\n  script: echo ok\n", "a.go": "package a\n"})
	for _, c := range []struct {
		schema string
		args   []string
	}{
		{"capabilities", []string{"capabilities"}},
		{"gitlab", []string{"gitlab", "-root", root}},
		{"pathfilters", []string{"pathfilters", "--root", filepath.Join("testdata", "pathfilters"), "--map", "pathfilter-map.json"}},
		{"resources-policies", []string{"resources", "-policies", "-in-process", "-root", root, "p.json"}},
		{"rollup", []string{"rollup", "-root", root}},
		{"treedelta", []string{"treedelta", root, root}},
	} {
		t.Run(c.schema, func(t *testing.T) {
			out, errw, _ := runCmd(t, c.args...)
			if out == "" {
				t.Fatalf("no output: %s", errw)
			}
			if err := validator(t, c.schema)([]byte(out)); err != nil {
				t.Fatal(err)
			}
		})
	}
}
