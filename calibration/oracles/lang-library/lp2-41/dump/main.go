// Command dump writes the IDL surface facts of one file as JSON, for the
// LP2-41 grade. With a second argument it also writes, for an OpenAPI document,
// the copy whose path items are empty and whose named schemas are all
// {type: object}. Tier: provisional.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "dump:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	src, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	var res extractor.DocResult
	if filepath.Ext(args[0]) == ".proto" {
		res, err = extractor.NewProtoExtractor().ExtractDoorDoc("s", filepath.Base(args[0]), src)
	} else {
		var x *extractor.DocExtractor
		if x, err = extractor.NewDocDialectExtractor("openapi"); err == nil {
			res, err = x.ExtractDoc("s", filepath.Base(args[0]), src)
		}
	}
	if err != nil {
		return err
	}
	if len(args) > 1 {
		if err := stub(src, args[1]); err != nil {
			return err
		}
	}
	facts := [][3]string{}
	for _, f := range res.Facts {
		facts = append(facts, [3]string{f.Entity, f.Key, f.Value})
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"incomplete": res.Incomplete != "", "facts": facts})
}

func stub(src []byte, out string) error {
	var doc struct {
		OpenAPI    string         `yaml:"openapi"`
		Paths      map[string]any `yaml:"paths"`
		Webhooks   map[string]any `yaml:"webhooks"`
		Components struct {
			Schemas map[string]any `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return err
	}
	empty := func(in map[string]any, value map[string]any) map[string]any {
		m := map[string]any{}
		for k := range in {
			m[k] = value
		}
		return m
	}
	b, err := json.Marshal(map[string]any{
		"openapi":    doc.OpenAPI,
		"info":       map[string]any{"title": "t", "version": "1"},
		"paths":      empty(doc.Paths, map[string]any{}),
		"webhooks":   empty(doc.Webhooks, map[string]any{}),
		"components": map[string]any{"schemas": empty(doc.Components.Schemas, map[string]any{"type": "object"})},
	})
	if err != nil {
		return err
	}
	return os.WriteFile(out, b, 0o600)
}
