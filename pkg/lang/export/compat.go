package export

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Envelope is the frame of a machine output: the schema it follows, that
// schema's version and tier, what produced it, what it read and the answer.
type Envelope struct {
	Schema        string `json:"schema"`
	SchemaVersion int    `json:"schema_version"`
	Tier          string `json:"tier"`
	Provenance    any    `json:"provenance"`
	Coverage      any    `json:"coverage"`
	Payload       any    `json:"payload"`
}

// SchemaBreak is one incompatible change, at a JSON pointer into the older schema.
type SchemaBreak struct {
	Schema   string `json:"schema"`
	Position string `json:"position"`
	Kind     string `json:"kind"`
}

// CompareSchemas lists what each *.schema.json of older promises and current no
// longer does: a removed schema or key, a retyped value and a shrunk closed
// set. Added schemas, keys and members pass. A file that cannot be read or
// parsed, a reference that does not resolve and an older tree with no schema
// are errors, never a pass. It does not compare required lists or bounds.
func CompareSchemas(older, current fs.FS) ([]SchemaBreak, error) {
	files, err := fs.Glob(older, "*.schema.json")
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("no *.schema.json file to compare with")
	}
	out := []SchemaBreak{}
	for _, file := range files {
		name := strings.TrimSuffix(file, ".schema.json")
		was, err := readSchema(older, file)
		if err != nil {
			return nil, fmt.Errorf("copy %s: %w", file, err)
		}
		now, err := readSchema(current, file)
		if errors.Is(err, fs.ErrNotExist) {
			out = append(out, SchemaBreak{name, "#", "removed-schema"})
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("current %s: %w", file, err)
		}
		c := &comparison{was: was, now: now}
		found := c.node(was, now, "#", map[[2]string]bool{})
		if c.err != nil {
			return nil, fmt.Errorf("%s: %w", file, c.err)
		}
		for _, b := range found {
			b.Schema = name
			out = append(out, b)
		}
	}
	slices.SortFunc(out, func(a, b SchemaBreak) int {
		return cmp.Or(cmp.Compare(a.Schema, b.Schema), cmp.Compare(a.Position, b.Position), cmp.Compare(a.Kind, b.Kind))
	})
	return slices.Compact(out), nil
}

func readSchema(fsys fs.FS, file string) (map[string]any, error) {
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	// The decoder's error can quote the file, so it is not passed on.
	if json.Unmarshal(data, &doc) != nil || doc == nil {
		return nil, errors.New("not one JSON object")
	}
	return doc, nil
}

// comparison walks one older schema beside its current form.
type comparison struct {
	was, now map[string]any
	err      error
}

// resolve follows the local references of a node. Keys beside a $ref are laid
// over its target. It returns the pointers followed, which name the target.
func (c *comparison) resolve(root map[string]any, v any) (node map[string]any, ref string) {
	node, _ = v.(map[string]any)
	seen := map[string]bool{}
	for node != nil {
		r, ok := node["$ref"].(string)
		if !ok {
			break
		}
		pointer, local := strings.CutPrefix(r, "#/")
		target := any(root)
		for _, part := range strings.Split(pointer, "/") {
			m, _ := target.(map[string]any)
			target = m[strings.NewReplacer("~1", "/", "~0", "~").Replace(part)]
		}
		m, _ := target.(map[string]any)
		if !local || m == nil || seen[r] {
			c.err = errors.New("a $ref does not resolve inside the file")
			return nil, ref
		}
		seen[r], ref = true, r
		merged := maps.Clone(m)
		for k, value := range node {
			if k != "$ref" {
				merged[k] = value
			}
		}
		node = merged
	}
	return node, ref
}

// node compares one position. open holds the resolved pairs on the current
// path, which ends recursive schemas. A pair met again elsewhere is compared
// again.
func (c *comparison) node(was, now any, at string, open map[[2]string]bool) []SchemaBreak {
	a, aref := c.resolve(c.was, was)
	b, _ := c.resolve(c.now, now)
	// A bare reference is reported at its target. With keys beside it, the
	// position of the use is the one that holds them.
	if raw, _ := was.(map[string]any); aref != "" && len(raw) == 1 {
		at = aref
	}
	if aref != "" {
		x, _ := json.Marshal(a) // decoded JSON always marshals
		y, _ := json.Marshal(b)
		pair := [2]string{string(x), string(y)}
		if open[pair] {
			return nil
		}
		open[pair] = true
		defer delete(open, pair)
	}
	var out []SchemaBreak
	add := func(position, kind string) { out = append(out, SchemaBreak{Position: position, Kind: kind}) }
	if a == nil {
		// A boolean schema or nothing: it promised no key, type or member.
		return nil
	}
	if wasSet := closedSet(a); wasSet != nil {
		if nowSet := closedSet(b); nowSet != nil {
			for member := range wasSet {
				if !nowSet[member] {
					add(at, "shrunk-closed-set")
					break
				}
			}
		}
	}
	if types := typesOf(a); types != nil && !reflect.DeepEqual(types, typesOf(b)) {
		add(at, "retyped")
	}
	for _, keyword := range []string{"properties", "patternProperties"} {
		old, _ := a[keyword].(map[string]any)
		cur, _ := b[keyword].(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(old)) {
			position := at + "/" + keyword + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key)
			if next, ok := cur[key]; ok {
				out = append(out, c.node(old[key], next, position, open)...)
			} else {
				add(position, "removed-key")
			}
		}
	}
	for _, keyword := range []string{"items", "additionalProperties", "then", "else"} {
		if old, ok := a[keyword].(map[string]any); ok {
			out = append(out, c.node(old, b[keyword], at+"/"+keyword, open)...)
		}
	}
	for _, keyword := range []string{"allOf", "prefixItems"} {
		old, _ := a[keyword].([]any)
		cur, _ := b[keyword].([]any)
		for i := range old {
			var next any
			if i < len(cur) {
				next = cur[i]
			}
			out = append(out, c.node(old[i], next, at+"/"+keyword+"/"+strconv.Itoa(i), open)...)
		}
	}
	for _, keyword := range []string{"oneOf", "anyOf"} {
		old, _ := a[keyword].([]any)
		cur, _ := b[keyword].([]any)
		// A closed set may move between a choice of constants and an enum.
		if closedSet(a) != nil && closedSet(b) != nil {
			continue
		}
		for i, branch := range old {
			position := at + "/" + keyword + "/" + strconv.Itoa(i)
			out = append(out, c.branch(branch, cur, position, open)...)
		}
	}
	return out
}

// branch compares an older choice with the current choice that keeps most of it.
func (c *comparison) branch(was any, choices []any, at string, open map[[2]string]bool) []SchemaBreak {
	if len(choices) == 0 {
		return []SchemaBreak{{Position: at, Kind: "removed-branch"}}
	}
	var best []SchemaBreak
	for i, choice := range choices {
		found := c.node(was, choice, at, open)
		if i == 0 || len(found) < len(best) {
			best = found
		}
		if len(found) == 0 {
			break
		}
	}
	return best
}

// closedSet is the values a node allows, or nil when it names no closed set.
func closedSet(node map[string]any) map[string]bool {
	var values []any
	if list, ok := node["enum"].([]any); ok {
		values = list
	} else if one, ok := node["const"]; ok {
		values = []any{one}
	} else {
		choices, ok := node["oneOf"].([]any)
		if !ok {
			choices, _ = node["anyOf"].([]any)
		}
		for _, choice := range choices {
			m, _ := choice.(map[string]any)
			one, ok := m["const"]
			if !ok {
				return nil
			}
			values = append(values, one)
		}
	}
	if values == nil {
		return nil
	}
	set := map[string]bool{}
	for _, v := range values {
		b, _ := json.Marshal(v) // a decoded JSON value always marshals
		set[string(b)] = true
	}
	return set
}

// typesOf is the JSON types a node declares or its keywords imply, or nil when
// it says nothing about the type.
func typesOf(node map[string]any) map[string]bool {
	set := map[string]bool{}
	switch t := node["type"].(type) {
	case string:
		set[t] = true
	case []any:
		for _, one := range t {
			if s, ok := one.(string); ok {
				set[s] = true
			}
		}
	default:
		for member := range closedSet(node) {
			switch {
			case strings.HasPrefix(member, `"`):
				set["string"] = true
			case member == "true" || member == "false":
				set["boolean"] = true
			case member == "null":
				set["null"] = true
			case strings.ContainsAny(member, ".eE"):
				set["number"] = true
			case strings.HasPrefix(member, "{"):
				set["object"] = true
			case strings.HasPrefix(member, "["):
				set["array"] = true
			default:
				set["integer"] = true
			}
		}
		if _, ok := node["properties"]; ok {
			set["object"] = true
		}
		if _, ok := node["items"]; ok {
			set["array"] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}
