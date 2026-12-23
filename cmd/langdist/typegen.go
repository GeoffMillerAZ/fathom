package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	tsTypesFile  = "fathom_lang.d.ts"
	pyTypesFile  = "schema_types.py"
	schemaSuffix = ".schema.json"
)

// schemaKeywords is every keyword the generator knows. Any other keyword stops it. The bounds, patterns
// and encodings do not change a type, so they are known and not translated.
var schemaKeywords = map[string]bool{
	"$schema": true, "$id": true, "x-tier": true, "title": true, "description": true, "$defs": true, "$ref": true,
	"type": true, "properties": true, "required": true, "additionalProperties": true, "items": true,
	"enum": true, "const": true, "oneOf": true, "anyOf": true,
	"if": true, "then": true, "else": true, "not": true, "dependentRequired": true,
	"minimum": true, "maximum": true, "pattern": true, "minLength": true, "contentEncoding": true,
	"minItems": true, "maxItems": true, "uniqueItems": true,
}

type typeKind int

const (
	kindScalar typeKind = iota // name is string, integer, number, boolean, null or unknown
	kindLiteral
	kindRef
	kindList
	kindMap
	kindUnion
	kindTuple // a constant list, one literal per position
)

type typeExpr struct {
	kind typeKind
	name string // scalar name, literal in JSON form, or referenced type
	args []typeExpr
}

type typeField struct {
	name                string
	optional, forbidden bool
	value               typeExpr
}

// typeDecl is one named type: an object with fields, or an alias of an expression.
type typeDecl struct {
	object bool
	fields []typeField
	alias  typeExpr
	notes  []string
}

type typeBuilder struct {
	schema string // file name, for errors
	prefix string
	decls  map[string]*typeDecl
}

// GenerateTypes reads every *.schema.json in dir and returns the TypeScript declaration file and the Python
// typed-dictionary module. Each schema gives one type named after its file, and each $defs entry and inline
// object gives a type under that name. It never writes any: what a schema does not say is unknown or object.
func GenerateTypes(dir string) (ts, py []byte, err error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*"+schemaSuffix))
	if err != nil {
		return nil, nil, err
	}
	if len(paths) == 0 {
		return nil, nil, errors.New("no schema files found")
	}
	slices.Sort(paths)
	decls := map[string]*typeDecl{}
	for _, path := range paths {
		if err := addSchema(path, decls); err != nil {
			return nil, nil, err
		}
	}
	return renderTS(decls), renderPython(decls), nil
}

func addSchema(path string, decls map[string]*typeDecl) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	b := &typeBuilder{schema: filepath.Base(path), decls: decls}
	for _, part := range strings.Split(strings.TrimSuffix(b.schema, schemaSuffix), "-") {
		if part != "" {
			b.prefix += strings.ToUpper(part[:1]) + part[1:]
		}
	}
	var root map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return fmt.Errorf("%s: %w", b.schema, err)
	}
	if err := b.check(root, "#"); err != nil {
		return err
	}
	defs, _ := root["$defs"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(defs)) {
		if err := b.declare(b.prefix+"_"+name, defs[name], "#/$defs/"+name); err != nil {
			return err
		}
	}
	return b.declare(b.prefix, root, "#")
}

func (b *typeBuilder) fail(pos, format string, args ...any) error {
	return fmt.Errorf("%s %s: %s", b.schema, pos, fmt.Sprintf(format, args...))
}

// check walks every subschema, the conditional ones included, so no keyword goes unseen.
func (b *typeBuilder) check(node any, pos string) error {
	if _, ok := node.(bool); ok {
		return nil
	}
	m, ok := node.(map[string]any)
	if !ok {
		return b.fail(pos, "not a schema")
	}
	for _, key := range slices.Sorted(maps.Keys(m)) {
		if !schemaKeywords[key] {
			return b.fail(pos, "unknown keyword %q", key)
		}
		at := pos + "/" + key
		switch key {
		case "properties", "$defs":
			children, ok := m[key].(map[string]any)
			if !ok {
				return b.fail(at, "not an object")
			}
			for _, name := range slices.Sorted(maps.Keys(children)) {
				if err := b.check(children[name], at+"/"+name); err != nil {
					return err
				}
			}
		case "items", "additionalProperties", "not", "if", "then", "else":
			if err := b.check(m[key], at); err != nil {
				return err
			}
		case "oneOf", "anyOf":
			list, ok := m[key].([]any)
			if !ok || len(list) == 0 {
				return b.fail(at, "not a list of schemas")
			}
			for i, child := range list {
				if err := b.check(child, at+"/"+strconv.Itoa(i)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// declare adds the named type for node.
func (b *typeBuilder) declare(name string, node any, pos string) error {
	if _, taken := b.decls[name]; taken {
		return b.fail(pos, "two types are named %s", name)
	}
	d := &typeDecl{}
	b.decls[name] = d
	m, ok := node.(map[string]any)
	if !ok {
		return b.fail(pos, "a boolean schema has no type")
	}
	if m["type"] == "object" && m["properties"] != nil {
		b.narrowing(m, "", d)
		return b.object(name, m, pos, d)
	}
	expr, err := b.expr(name, m, pos, d, "")
	d.alias = expr
	return err
}

func (b *typeBuilder) object(name string, m map[string]any, pos string, d *typeDecl) error {
	if extra, ok := m["additionalProperties"].(map[string]any); ok && extra != nil {
		return b.fail(pos, "properties beside a schema in additionalProperties is not supported")
	}
	d.object = true
	props, _ := m["properties"].(map[string]any)
	required := stringList(m["required"])
	for _, r := range required {
		if _, ok := props[r]; !ok {
			return b.fail(pos, "required field %q has no property", r)
		}
	}
	for _, field := range slices.Sorted(maps.Keys(props)) {
		f := typeField{name: field, optional: !slices.Contains(required, field)}
		if props[field] == false {
			f.forbidden = true
		} else {
			child, ok := props[field].(map[string]any)
			if !ok {
				return b.fail(pos+"/properties/"+field, "the schema true has no type")
			}
			value, err := b.expr(name+"_"+field, child, pos+"/properties/"+field, d, field)
			if err != nil {
				return err
			}
			f.value = value
		}
		d.fields = append(d.fields, f)
	}
	return nil
}

// expr translates one subschema. name is the type it declares if it needs one, and d and label say where to
// put a comment about a narrowing the type cannot hold.
func (b *typeBuilder) expr(name string, m map[string]any, pos string, d *typeDecl, label string) (typeExpr, error) {
	var none typeExpr
	_, hasType := m["type"]
	_, hasRef := m["$ref"]
	_, hasConst := m["const"]
	_, hasEnum := m["enum"]
	based := hasType || hasRef || hasConst || hasEnum
	if !based {
		for _, key := range []string{"oneOf", "anyOf"} {
			list, ok := m[key].([]any)
			if !ok {
				continue
			}
			var parts []typeExpr
			for i, child := range list {
				at := pos + "/" + key + "/" + strconv.Itoa(i)
				cm, ok := child.(map[string]any)
				if !ok {
					return none, b.fail(at, "a boolean schema has no type")
				}
				part, err := b.expr(name+"_"+strconv.Itoa(i+1), cm, at, d, label)
				if err != nil {
					return none, err
				}
				parts = append(parts, part)
			}
			b.narrowing(without(m, key), label, d)
			return union(parts), nil
		}
		return none, b.fail(pos, "no type, $ref, const, enum, oneOf or anyOf")
	}
	if !(m["type"] == "object" && m["properties"] != nil) {
		b.narrowing(m, label, d)
	}
	if hasRef {
		ref, _ := m["$ref"].(string)
		def, ok := strings.CutPrefix(ref, "#/$defs/")
		if !ok || hasType || hasConst || hasEnum {
			return none, b.fail(pos, "unsupported $ref")
		}
		return typeExpr{kind: kindRef, name: b.prefix + "_" + def}, nil
	}
	if hasConst {
		list, ok := m["const"].([]any)
		if !ok {
			return b.literal(m["const"], pos+"/const")
		}
		tuple := typeExpr{kind: kindTuple}
		for _, v := range list {
			part, err := b.literal(v, pos+"/const")
			if err != nil {
				return none, err
			}
			tuple.args = append(tuple.args, part)
		}
		return tuple, nil
	}
	if hasEnum {
		values, ok := m["enum"].([]any)
		if !ok || len(values) == 0 {
			return none, b.fail(pos+"/enum", "not a list of values")
		}
		var parts []typeExpr
		for _, v := range values {
			part, err := b.literal(v, pos+"/enum")
			if err != nil {
				return none, err
			}
			parts = append(parts, part)
		}
		return union(parts), nil
	}
	kinds := stringList(m["type"])
	if one, ok := m["type"].(string); ok {
		kinds = []string{one}
	}
	if len(kinds) == 0 {
		return none, b.fail(pos+"/type", "not a type name")
	}
	var parts []typeExpr
	for _, kind := range kinds {
		switch kind {
		case "string", "integer", "number", "boolean", "null":
			parts = append(parts, typeExpr{kind: kindScalar, name: kind})
		case "array":
			item := typeExpr{kind: kindScalar, name: "unknown"}
			if raw, ok := m["items"]; ok {
				child, ok := raw.(map[string]any)
				if !ok {
					return none, b.fail(pos+"/items", "a boolean schema has no type")
				}
				var err error
				if item, err = b.expr(name+"_item", child, pos+"/items", d, label); err != nil {
					return none, err
				}
			}
			parts = append(parts, typeExpr{kind: kindList, args: []typeExpr{item}})
		case "object":
			part, err := b.objectExpr(name, m, pos, d, label)
			if err != nil {
				return none, err
			}
			parts = append(parts, part)
		default:
			return none, b.fail(pos+"/type", "unknown type %q", kind)
		}
	}
	return union(parts), nil
}

func (b *typeBuilder) objectExpr(name string, m map[string]any, pos string, d *typeDecl, label string) (typeExpr, error) {
	var none typeExpr
	if m["properties"] != nil {
		if _, taken := b.decls[name]; taken {
			return none, b.fail(pos, "two types are named %s", name)
		}
		nested := &typeDecl{}
		b.decls[name] = nested
		b.narrowing(m, "", nested)
		return typeExpr{kind: kindRef, name: name}, b.object(name, m, pos, nested)
	}
	value := typeExpr{kind: kindScalar, name: "unknown"}
	if child, ok := m["additionalProperties"].(map[string]any); ok {
		var err error
		if value, err = b.expr(name+"_value", child, pos+"/additionalProperties", d, label); err != nil {
			return none, err
		}
	}
	return typeExpr{kind: kindMap, args: []typeExpr{value}}, nil
}

func (b *typeBuilder) literal(v any, pos string) (typeExpr, error) {
	switch x := v.(type) {
	case nil:
		return typeExpr{kind: kindScalar, name: "null"}, nil
	case json.Number:
		if _, err := strconv.ParseInt(x.String(), 10, 64); err != nil {
			return typeExpr{}, b.fail(pos, "a literal number must be an integer")
		}
	case string, bool:
	default:
		return typeExpr{}, b.fail(pos, "a literal must be a string, integer, boolean or null")
	}
	return typeExpr{kind: kindLiteral, name: jsonText(v)}, nil
}

// narrowing names in a comment what the schema narrows and the type does not.
func (b *typeBuilder) narrowing(m map[string]any, label string, d *typeDecl) {
	var said []string
	if cond, ok := m["if"]; ok {
		text := "if " + describe(cond)
		if then, ok := m["then"]; ok {
			text += " then " + describe(then)
		}
		if other, ok := m["else"]; ok {
			text += " else " + describe(other)
		}
		said = append(said, text)
	}
	if not, ok := m["not"]; ok {
		said = append(said, "not "+describe(not))
	}
	if dep, ok := m["dependentRequired"]; ok {
		said = append(said, "dependentRequired "+jsonText(dep))
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if list, ok := m[key].([]any); ok {
			parts := make([]string, len(list))
			for i, child := range list {
				parts[i] = describe(child)
			}
			said = append(said, key+" "+strings.Join(parts, " | "))
		}
	}
	for _, text := range said {
		if label != "" {
			text = label + ": " + text
		}
		if !slices.Contains(d.notes, "Narrowed: "+text) {
			d.notes = append(d.notes, "Narrowed: "+text)
		}
	}
}

// describe renders a condition compactly, without its descriptions.
func describe(node any) string {
	return jsonText(stripDescriptions(node))
}

func stripDescriptions(node any) any {
	switch x := node.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, v := range x {
			if _, text := v.(string); k == "description" && text {
				continue
			}
			out[k] = stripDescriptions(v)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, v := range x {
			out[i] = stripDescriptions(v)
		}
		return out
	}
	return node
}

func jsonText(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// Values decoded from JSON always encode again.
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}

func stringList(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, e := range list {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func without(m map[string]any, key string) map[string]any {
	out := maps.Clone(m)
	delete(out, key)
	return out
}

func union(parts []typeExpr) typeExpr {
	if len(parts) == 1 {
		return parts[0]
	}
	return typeExpr{kind: kindUnion, args: parts}
}

const generatedNote = "Generated by `langdist types` from the fathom-lang schemas. Do not edit. Provisional."

var tsScalars = map[string]string{"string": "string", "integer": "number", "number": "number", "boolean": "boolean", "null": "null", "unknown": "unknown"}

func tsExpr(e typeExpr) string {
	switch e.kind {
	case kindScalar:
		return tsScalars[e.name]
	case kindTuple:
		parts := make([]string, len(e.args))
		for i, a := range e.args {
			parts[i] = tsExpr(a)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case kindList:
		item := tsExpr(e.args[0])
		if strings.Contains(item, " | ") {
			item = "(" + item + ")"
		}
		return item + "[]"
	case kindMap:
		return "{ [key: string]: " + tsExpr(e.args[0]) + " }"
	case kindUnion:
		var parts []string
		for _, a := range e.args {
			if s := tsExpr(a); !slices.Contains(parts, s) {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " | ")
	}
	return e.name
}

func renderTS(decls map[string]*typeDecl) []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "// %s\n", generatedNote)
	for _, name := range slices.Sorted(maps.Keys(decls)) {
		d := decls[name]
		out.WriteString("\n")
		for _, note := range d.notes {
			fmt.Fprintf(&out, "// %s\n", note)
		}
		if !d.object {
			fmt.Fprintf(&out, "export type %s = %s;\n", name, tsExpr(d.alias))
			continue
		}
		fmt.Fprintf(&out, "export interface %s {\n", name)
		for _, f := range d.fields {
			mark, value := "", "never"
			if f.optional || f.forbidden {
				mark = "?"
			}
			if !f.forbidden {
				value = tsExpr(f.value)
			}
			fmt.Fprintf(&out, "  %s%s: %s;\n", jsonText(f.name), mark, value)
		}
		out.WriteString("}\n")
	}
	return out.Bytes()
}

var pyScalars = map[string]string{"string": "str", "integer": "int", "number": "float", "boolean": "bool", "null": "None", "unknown": "object"}

func pyExpr(e typeExpr) string {
	switch e.kind {
	case kindScalar:
		return pyScalars[e.name]
	case kindLiteral:
		return "Literal[" + pyLiteral(e.name) + "]"
	case kindTuple:
		// JSON reads it as a list, which Python cannot type by position.
		return "List[" + pyExpr(union(e.args)) + "]"
	case kindList:
		return "List[" + pyExpr(e.args[0]) + "]"
	case kindMap:
		return "Dict[str, " + pyExpr(e.args[0]) + "]"
	case kindUnion:
		var literals, parts []string
		for _, a := range e.args {
			if a.kind == kindLiteral {
				literals = append(literals, pyLiteral(a.name))
			} else if s := pyExpr(a); !slices.Contains(parts, s) {
				parts = append(parts, s)
			}
		}
		if len(literals) > 0 {
			parts = append([]string{"Literal[" + strings.Join(literals, ", ") + "]"}, parts...)
		}
		if len(parts) == 1 {
			return parts[0]
		}
		return "Union[" + strings.Join(parts, ", ") + "]"
	}
	// Every reference is quoted, so the order of the declarations does not matter.
	return `"` + e.name + `"`
}

func pyLiteral(text string) string {
	switch text {
	case "true":
		return "True"
	case "false":
		return "False"
	}
	return text
}

// renderPython uses the functional TypedDict form, because a field can be named like a Python keyword.
func renderPython(decls map[string]*typeDecl) []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "# %s\n# Importing this module needs Python 3.11 or later.\n\n", generatedNote)
	out.WriteString("from typing import Dict, List, Literal, NotRequired, TypeAlias, TypedDict, Union\n")
	for _, name := range slices.Sorted(maps.Keys(decls)) {
		d := decls[name]
		out.WriteString("\n")
		for _, note := range d.notes {
			fmt.Fprintf(&out, "# %s\n", note)
		}
		if !d.object {
			fmt.Fprintf(&out, "%s: TypeAlias = %s\n", name, pyExpr(d.alias))
			continue
		}
		var fields []string
		for _, f := range d.fields {
			if f.forbidden {
				fmt.Fprintf(&out, "# Never present: %s\n", jsonText(f.name))
				continue
			}
			value := pyExpr(f.value)
			if f.optional {
				value = "NotRequired[" + value + "]"
			}
			fields = append(fields, fmt.Sprintf("    %s: %s,\n", jsonText(f.name), value))
		}
		fmt.Fprintf(&out, "%s = TypedDict(%q, {\n%s})\n", name, name, strings.Join(fields, ""))
	}
	return out.Bytes()
}

// writeTypes generates both files from the schemas in dir and writes them into out.
func writeTypes(dir, out string) ([]string, error) {
	ts, py, err := GenerateTypes(dir)
	if err != nil {
		return nil, err
	}
	if err := writeFileIn(out, tsTypesFile, ts); err != nil {
		return nil, err
	}
	if err := writeFileIn(out, pyTypesFile, py); err != nil {
		return nil, err
	}
	return []string{tsTypesFile, pyTypesFile}, nil
}
