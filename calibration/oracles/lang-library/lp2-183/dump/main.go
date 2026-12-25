// Command dump writes the IDL surface facts of one file as JSON, for the
// LP2-183 grade. For an OpenAPI document it also writes the property types of a
// second walk that shares no code with the extractor. With three arguments it
// writes an OpenAPI document twice, the second time with up to 5 property
// types changed. Tier: provisional.
package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "dump:", err)
		os.Exit(1)
	}
}

func parse(path string) (map[string]any, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc := map[string]any{}
	if filepath.Ext(path) == ".json" {
		return doc, json.Unmarshal(src, &doc)
	}
	return doc, yaml.Unmarshal(src, &doc)
}

type property struct {
	schema, field string
	of            map[string]any
}

func properties(doc map[string]any) []property {
	components, _ := doc["components"].(map[string]any)
	out := []property{}
	for _, section := range []any{components["schemas"], doc["definitions"]} {
		schemas, _ := section.(map[string]any)
		for name, raw := range schemas {
			schema, _ := raw.(map[string]any)
			props, _ := schema["properties"].(map[string]any)
			for field, value := range props {
				if _, ref := value.(string); ref && field == "$ref" {
					continue
				}
				out = append(out, property{name, field, props})
			}
		}
	}
	return out
}

func walk(value any, depth int) string {
	s, ok := value.(map[string]any)
	if !ok || depth > 8 {
		return "unknown"
	}
	for _, k := range []string{"allOf", "anyOf", "oneOf", "$dynamicRef", "properties", "patternProperties"} {
		if _, has := s[k]; has {
			return "unknown"
		}
	}
	if _, has := s["additionalProperties"].(map[string]any); has {
		return "unknown"
	}
	if ref, has := s["$ref"]; has {
		text, _ := ref.(string)
		parts := strings.Split(strings.ReplaceAll(text, "#", "/"), "/")
		last := parts[len(parts)-1]
		if last == "" || strings.Trim(last, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._~-") != "" {
			return "unknown"
		}
		return "#" + last
	}
	declared, has := s["type"]
	if !has {
		return "unknown"
	}
	list, many := declared.([]any)
	if !many {
		list = []any{declared}
	}
	words := map[string]bool{}
	for _, item := range list {
		word, isText := item.(string)
		if item == nil && many {
			word, isText = "null", true
		}
		format, _ := s["format"].(string)
		switch {
		case !isText:
			return "unknown"
		case word == "array":
			if items, has := s["items"]; has {
				word = "array<" + walk(items, depth+1) + ">"
			}
		case word == "null":
		case word == "string" || word == "number" || word == "integer" || word == "boolean" || word == "object":
			switch format {
			case "int32", "int64", "float", "double", "date", "date-time", "byte", "binary":
				word += ":" + format
			}
		default:
			return "unknown"
		}
		words[word] = true
	}
	if len(words) == 0 {
		return "unknown"
	}
	out := []string{}
	for w := range words {
		out = append(out, w)
	}
	slices.Sort(out)
	return strings.Join(out, "|")
}

// seed changes the declared type of up to 5 properties, the lowest digest of
// the name first.
func seed(path, oldPath, newPath string) error {
	doc, err := parse(path)
	if err != nil {
		return err
	}
	write := func(to string) error {
		b, err := json.MarshalIndent(doc, "", " ")
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o600)
	}
	if err := write(oldPath); err != nil {
		return err
	}
	all := properties(doc)
	rank := func(p property) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(p.schema+"\x00"+p.field))) }
	slices.SortFunc(all, func(a, b property) int { return cmp.Compare(rank(a), rank(b)) })
	done := [][2]string{}
	for _, p := range all[:min(5, len(all))] {
		next := "boolean"
		if walk(p.of[p.field], 0) == "boolean" {
			next = "integer"
		}
		p.of[p.field] = map[string]any{"type": next}
		done = append(done, [2]string{p.schema, p.field})
	}
	if err := write(newPath); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(done)
}

func run(args []string) error {
	if len(args) == 3 {
		return seed(args[0], args[1], args[2])
	}
	src, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	var res extractor.DocResult
	native := [][3]string{}
	if filepath.Ext(args[0]) == ".proto" {
		res, err = extractor.NewProtoExtractor().ExtractDoorDoc("s", filepath.Base(args[0]), src)
	} else {
		var x *extractor.DocExtractor
		if x, err = extractor.NewDocDialectExtractor("openapi"); err == nil {
			res, err = x.ExtractDoc("s", filepath.Base(args[0]), src)
		}
		if err == nil {
			var doc map[string]any
			if doc, err = parse(args[0]); err == nil {
				for _, p := range properties(doc) {
					native = append(native, [3]string{p.schema, p.field, walk(p.of[p.field], 0)})
				}
			}
		}
	}
	if err != nil {
		return err
	}
	facts := [][4]any{}
	for _, f := range res.Facts {
		facts = append(facts, [4]any{f.Entity, f.Key, f.Value, f.Line})
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"facts": facts, "native": native})
}
