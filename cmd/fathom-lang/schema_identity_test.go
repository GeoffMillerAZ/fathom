package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The identity is additive and belongs to the document or stream header, never
// to individual stream records. Mirrors are published as the same bytes.
func TestExistingSchemaIdentity(t *testing.T) {
	names := strings.Fields("affected-brief affected-keys affected agent-config align archive at callfit callkeys catalog-diff check cite claim-set closure-brief closure-go-packages closure-rows closure commands cycles delta-cue delta-graphql deps-rows deps-tree deps dialects dossier envjoin extract facts ignored interface-diff interface inventory keys links-brief links lockfile mutants needs-target needs outline owners pathfilters-changed paths receipt resolve review-brief review rows segment stoppers tasks unused-exports window")
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			file := name + ".schema.json"
			b, err := os.ReadFile(filepath.Join("schemas", file))
			if err != nil {
				t.Fatal(err)
			}
			mirror, err := os.ReadFile(filepath.Join("..", "..", "docs", "schema", "fathom-lang", file))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(b, mirror) {
				t.Fatal("mirror differs")
			}
			var doc map[string]any
			if err := json.Unmarshal(b, &doc); err != nil {
				t.Fatal(err)
			}
			tier := doc["x-tier"]
			var targets []map[string]any
			switch name {
			case "archive", "rows", "deps-rows", "closure-rows":
				defs := doc["$defs"].(map[string]any)
				targets = append(targets, defs["HeaderRow"].(map[string]any))
				for _, branch := range doc["oneOf"].([]any) {
					ref := branch.(map[string]any)["$ref"].(string)
					k := strings.TrimPrefix(ref, "#/$defs/")
					v := defs[k]
					if k == "HeaderRow" {
						continue
					}
					def := v.(map[string]any)
					if props, ok := def["properties"].(map[string]any); ok {
						if _, ok := props["schema"]; ok {
							t.Errorf("%s has schema identity", k)
						}
						if _, ok := props["tier"]; ok && !(name == "rows" && k == "SymbolRow") {
							t.Errorf("%s has tier identity", k)
						}
					}
				}
			case "keys":
				for _, branch := range doc["oneOf"].([]any) {
					targets = append(targets, branch.(map[string]any))
				}
			case "resolve":
				defs := doc["$defs"].(map[string]any)
				for _, branch := range doc["oneOf"].([]any) {
					ref := branch.(map[string]any)["$ref"].(string)
					targets = append(targets, defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any))
				}
			default:
				targets = append(targets, doc)
			}
			for _, target := range targets {
				props := target["properties"].(map[string]any)
				for field, want := range map[string]any{"schema": name, "tier": tier} {
					p, ok := props[field].(map[string]any)
					if !ok || p["const"] != want {
						t.Errorf("%s const = %v, want %v", field, p, want)
					}
					if required, ok := target["required"].([]any); ok {
						for _, r := range required {
							if r == field {
								t.Errorf("%s must be optional", field)
							}
						}
					}
				}
			}
		})
	}
}
