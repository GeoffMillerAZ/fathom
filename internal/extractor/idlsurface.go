package extractor

import (
	"regexp"
	"slices"
	"strings"

	"github.com/emicklei/proto"
)

// The IDL surface family (LP2-41): the declared types, their fields with
// required-ness, and the operations of a protobuf or OpenAPI file. The keys
// are closed:
//
//   - idl.type on a type: enum, message, schema or service
//   - idl.field.<name> on a type: optional, required or unknown
//   - idl.fieldtype.<name> on a type: the declared type of a field, or unknown
//     for a composed or inline one
//   - idl.operation on an rpc or on "METHOD path": declared
//   - idl.unread: why the facts of an entity may be short
//   - idl.package and idl.import on a protobuf file: the package it states and
//     each file it imports
//
// The type of a protobuf field that the file declares is its full name without
// the package. Any other message or enum keeps its written name after
// "unresolved ".
//
// A default, an example and any other value is never read into a fact.
const (
	idlType      = "idl.type"
	idlField     = "idl.field."
	idlFieldType = "idl.fieldtype."
	idlOperation = "idl.operation"
	idlUnread    = "idl.unread"
	idlPackage   = "idl.package"
	idlImport    = "idl.import"

	// idlUnresolved marks a type name that the file does not declare.
	idlUnresolved = "unresolved "

	idlOptional = "optional"
	idlRequired = "required"
	idlUnknown  = "unknown"
)

func addIDL(res *DocResult, entity, key, value string, line int) {
	res.Facts = append(res.Facts, DocFact{Entity: entity, Key: key, Value: value, Line: line})
}

// ExtractDoorDoc is ExtractReport with the file's surface facts, for the
// standalone door.
func (p *ProtoExtractor) ExtractDoorDoc(service, relPath string, src []byte) (DocResult, error) {
	def, reason := parseProto(src)
	nodes, incomplete := protoNodes(service, relPath, src, def, reason)
	res := DocResult{Nodes: nodes, Incomplete: incomplete}
	if incomplete != "" {
		// No declaration is listed, and the empty list is not an empty surface.
		addIDL(&res, "", idlUnread, "form", 1)
		return res, nil
	}
	if def != nil {
		protoSurface(&res, "", def.Elements, false)
		protoResolve(&res, protoHeader(&res, def.Elements))
		sortObsData(&res)
	}
	return res, nil
}

// protoHeader states the package and the imports, and returns the package.
func protoHeader(res *DocResult, elements []proto.Visitee) string {
	pkg := ""
	for _, element := range elements {
		switch e := element.(type) {
		case *proto.Package:
			pkg = e.Name
			addIDL(res, "", idlPackage, e.Name, e.Position.Line)
		case *proto.Import:
			addIDL(res, "", idlImport, e.Filename, e.Position.Line)
		}
	}
	return pkg
}

var protoScalars = []string{"bool", "bytes", "double", "fixed32", "fixed64", "float", "group", "int32", "int64",
	"sfixed32", "sfixed64", "sint32", "sint64", "string", "uint32", "uint64"}

// protoResolve rewrites the type name of every field fact as protoc's scope
// rules read it inside this file.
func protoResolve(res *DocResult, pkg string) {
	declared := map[string]bool{}
	for _, f := range res.Facts {
		if f.Key == idlType && f.Value != "service" {
			declared[f.Entity] = true
		}
	}
	for i, f := range res.Facts {
		if !strings.HasPrefix(f.Key, idlFieldType) {
			continue
		}
		// The name is the last word: of "repeated T", "map<K,T>" or "T".
		start := strings.LastIndexAny(f.Value, " ,") + 1
		name, isMap := f.Value[start:], strings.HasPrefix(f.Value, "map<")
		if isMap {
			name = strings.TrimSuffix(name, ">")
		}
		if slices.Contains(protoScalars, name) {
			continue
		}
		full, ok := protoTypeName(declared, pkg, f.Entity, name)
		if !ok {
			full = idlUnresolved + name
		}
		if isMap {
			full += ">"
		}
		res.Facts[i].Value = f.Value[:start] + full
	}
}

// protoTypeName is the name without the package of a type written in the
// message scope, when the file declares it. The innermost scope that knows the
// first part of the name decides.
func protoTypeName(declared map[string]bool, pkg, scope, written string) (string, bool) {
	join := func(a, b string) string { return strings.Trim(a+"."+b, ".") }
	local := func(full string) (string, bool) {
		if pkg != "" {
			var ok bool
			if full, ok = strings.CutPrefix(full, pkg+"."); !ok {
				return "", false
			}
		}
		return full, declared[full]
	}
	if full, ok := strings.CutPrefix(written, "."); ok {
		return local(full)
	}
	first, _, dotted := strings.Cut(written, ".")
	for outer := join(pkg, scope); ; outer = outer[:max(strings.LastIndexByte(outer, '.'), 0)] {
		head := join(outer, first)
		if _, ok := local(head); ok {
			return local(join(outer, written))
		}
		if head == pkg || strings.HasPrefix(pkg, head+".") {
			if name, ok := local(join(outer, written)); ok || dotted {
				return name, ok
			}
		}
		if outer == "" {
			return "", false
		}
	}
}

// protoPresenceSet reports whether a scope's options set a presence default
// that is not read: LEGACY_REQUIRED, or the aggregate form.
func protoPresenceSet(elements []proto.Visitee) bool {
	return slices.ContainsFunc(elements, func(element proto.Visitee) bool {
		o, ok := element.(*proto.Option)
		return ok && (o.Name == "features" ||
			o.Name == "features.field_presence" && o.Constant.Source == "LEGACY_REQUIRED")
	})
}

// protoSurface reads the declarations of one scope. scope is the dotted name
// of the enclosing message, "" at the top of the file. unsure means an
// enclosing scope sets a presence default that is not read.
func protoSurface(res *DocResult, scope string, elements []proto.Visitee, unsure bool) {
	unsure = unsure || protoPresenceSet(elements)
	qualify := func(name string) string {
		if scope == "" {
			return name
		}
		return scope + "." + name
	}
	field := func(name, kind string, required bool, options []*proto.Option, line int) {
		presence := idlOptional
		switch {
		case required:
			presence = idlRequired
		case unsure:
			presence = idlUnknown
		}
		for _, o := range options {
			switch {
			case o.Name == "features.field_presence" && o.Constant.Source == "LEGACY_REQUIRED":
				presence = idlRequired
			case o.Name == "features": // the aggregate form is not read
				presence = idlUnknown
			}
		}
		addIDL(res, scope, idlField+name, presence, line)
		addIDL(res, scope, idlFieldType+name, kind, line)
	}
	repeated := func(on bool, kind string) string {
		if on {
			return "repeated " + kind
		}
		return kind
	}
	// declare states a message, and that its fields may be unknown.
	declare := func(name string, members []proto.Visitee, line int) {
		addIDL(res, name, idlType, "message", line)
		if unsure || protoPresenceSet(members) {
			addIDL(res, name, idlUnread, "form", line)
		}
	}
	for _, element := range elements {
		switch e := element.(type) {
		case *proto.Message:
			if e.IsExtend {
				// The fields belong to a type that may be in another file.
				addIDL(res, e.Name, idlUnread, "extension", e.Position.Line)
				// A group there declares a message in this scope.
				for _, member := range e.Elements {
					if g, ok := member.(*proto.Group); ok {
						declare(qualify(g.Name), g.Elements, g.Position.Line)
						protoSurface(res, qualify(g.Name), g.Elements, unsure)
					}
				}
				continue
			}
			declare(qualify(e.Name), e.Elements, e.Position.Line)
			protoSurface(res, qualify(e.Name), e.Elements, unsure)
		case *proto.Group:
			field(strings.ToLower(e.Name), repeated(e.Repeated, "group"), e.Required, nil, e.Position.Line)
			declare(qualify(e.Name), e.Elements, e.Position.Line)
			protoSurface(res, qualify(e.Name), e.Elements, unsure)
		case *proto.NormalField:
			field(e.Name, repeated(e.Repeated, e.Type), e.Required, e.Options, e.Position.Line)
		case *proto.MapField:
			field(e.Name, "map<"+e.KeyType+","+e.Type+">", false, e.Options, e.Position.Line)
		case *proto.Oneof:
			for _, member := range e.Elements {
				switch m := member.(type) {
				case *proto.OneOfField:
					field(m.Name, m.Type, false, m.Options, m.Position.Line)
				case *proto.Group:
					protoSurface(res, scope, []proto.Visitee{m}, unsure)
				}
			}
		case *proto.Enum:
			addIDL(res, qualify(e.Name), idlType, "enum", e.Position.Line)
		case *proto.Service:
			addIDL(res, e.Name, idlType, "service", e.Position.Line)
			for _, member := range e.Elements {
				if rpc, ok := member.(*proto.RPC); ok {
					addIDL(res, e.Name+"."+rpc.Name, idlOperation, "declared", rpc.Position.Line)
				}
			}
		}
	}
}

var openAPIMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// openAPIEach calls f for every entry of a map node, in document order.
func openAPIEach(n *docNode, f func(key string, value *docNode)) {
	if n == nil || n.kind != docMap {
		return
	}
	for i, key := range n.keys {
		f(key, n.vals[i])
	}
}

func openAPIGet(n *docNode, key string) *docNode {
	var out *docNode
	openAPIEach(n, func(k string, v *docNode) {
		if k == key {
			out = v
		}
	})
	return out
}

// openAPIEntries calls f for every entry of the map of entries owner declares.
// A reference or any other shape is unread on owner, never an entry. A $ref
// whose value is not a string is an entry of that name.
func openAPIEntries(res *DocResult, owner string, n *docNode, f func(key string, value *docNode)) {
	switch {
	case n == nil || n.kind == docNull:
	case n.kind != docMap:
		addIDL(res, owner, idlUnread, "form", n.line)
	default:
		openAPIEach(n, func(key string, value *docNode) {
			if key == "$ref" && value.kind == docScalar {
				addIDL(res, owner, idlUnread, "reference", value.line)
				return
			}
			f(key, value)
		})
	}
}

// openAPIHasProperties reports whether a mapping under n declares properties.
func openAPIHasProperties(n *docNode, seen map[*docNode]bool) bool {
	if n == nil || seen[n] {
		return false
	}
	seen[n] = true // an alias shares its node
	if openAPIGet(n, "properties") != nil {
		return true
	}
	return slices.ContainsFunc(append(slices.Clone(n.vals), n.items...), func(child *docNode) bool {
		return openAPIHasProperties(child, seen)
	})
}

// openAPISurface reads one OpenAPI or Swagger document. Only named schemas
// list their fields. A schema written inline elsewhere is reported unread.
func openAPISurface(res *DocResult, root *docNode) {
	if openAPIGet(root, "openapi") == nil && openAPIGet(root, "swagger") == nil {
		return
	}
	inline := func(entity string, n *docNode) {
		if openAPIHasProperties(n, map[*docNode]bool{}) {
			addIDL(res, entity, idlUnread, "inline", n.line)
		}
	}
	for _, section := range []string{"paths", "webhooks"} {
		openAPIEntries(res, section, openAPIGet(root, section), func(route string, item *docNode) {
			if openAPIGet(item, "$ref") != nil {
				addIDL(res, route, idlUnread, "reference", item.line)
			}
			openAPIEach(item, func(method string, operation *docNode) {
				switch {
				case slices.Contains(openAPIMethods, method) && operation.kind == docMap:
					name := strings.ToUpper(method) + " " + route
					addIDL(res, name, idlOperation, "declared", operation.line)
					inline(name, operation)
					if callbacks := openAPIGet(operation, "callbacks"); callbacks != nil {
						addIDL(res, name, idlUnread, "nested", callbacks.line)
					}
				case method == "query" || method == "additionalOperations":
					addIDL(res, route, idlUnread, "form", operation.line)
				case method == "parameters":
					inline(route, operation)
				}
			})
		})
	}
	components := openAPIGet(root, "components")
	if ref := openAPIGet(components, "$ref"); ref != nil {
		addIDL(res, "components", idlUnread, "reference", ref.line)
	}
	schema := func(name string, n *docNode) { openAPISchema(res, name, n) }
	openAPIEntries(res, "components.schemas", openAPIGet(components, "schemas"), schema)
	openAPIEntries(res, "definitions", openAPIGet(root, "definitions"), schema)
	// Operations declared under a named callback or path item are not listed.
	for _, section := range []string{"callbacks", "pathItems"} {
		openAPIEntries(res, "components."+section, openAPIGet(components, section), func(name string, n *docNode) {
			addIDL(res, name, idlUnread, "nested", n.line)
		})
	}
	for _, section := range []string{"parameters", "responses", "requestBodies", "headers"} {
		openAPIEach(openAPIGet(components, section), inline)
		if section == "parameters" || section == "responses" {
			openAPIEach(openAPIGet(root, section), inline)
		}
	}
}

// openAPISchema reads a named schema. A field the schema does not list as
// required is unknown where composition or an unread list could require it.
func openAPISchema(res *DocResult, name string, schema *docNode) {
	addIDL(res, name, idlType, "schema", schema.line)
	if schema.kind != docMap {
		addIDL(res, name, idlUnread, "form", schema.line)
		return
	}
	open := false
	openAPIEach(schema, func(key string, value *docNode) {
		reason := ""
		switch key {
		case "$ref", "$dynamicRef":
			reason = "reference"
		case "allOf", "anyOf", "oneOf", "if", "dependentSchemas", "dependentRequired", "dependencies":
			reason = "composition"
		}
		if reason != "" {
			open = true
			addIDL(res, name, idlUnread, reason, value.line)
		}
	})
	required := map[string]bool{}
	if list := openAPIGet(schema, "required"); list != nil {
		if list.kind != docSeq {
			open = true
			addIDL(res, name, idlUnread, "form", list.line)
		}
		for _, item := range list.items {
			required[item.scalar] = true
		}
	}
	for _, key := range []string{"items", "additionalProperties", "patternProperties"} {
		if child := openAPIGet(schema, key); child != nil && openAPIHasProperties(child, map[*docNode]bool{}) {
			addIDL(res, name, idlUnread, "nested", child.line)
		}
	}
	openAPIEntries(res, name, openAPIGet(schema, "properties"), func(field string, property *docNode) {
		presence := idlOptional
		switch {
		case required[field]:
			presence = idlRequired
		case open:
			presence = idlUnknown
		}
		addIDL(res, name, idlField+field, presence, property.line)
		addIDL(res, name, idlFieldType+field, openAPIType(property, 0), property.line)
		if openAPIHasProperties(property, map[*docNode]bool{}) {
			addIDL(res, name, idlUnread, "nested", property.line)
		}
	})
}

var (
	openAPITypeWords = []string{"array", "boolean", "integer", "null", "number", "object", "string"}
	openAPIFormats   = []string{"binary", "byte", "date", "date-time", "double", "float", "int32", "int64"}
	// A component name, which is all a reference may show.
	openAPIName = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)
)

// openAPIType is the declared type of a property schema: the type word or
// words, "#name" of a reference, or "array<items>". A type written beside a
// reference follows it after "&". Composed, inline and every other form is
// unknown. No other string of the schema is returned. depth bounds items,
// which an alias can make circular.
func openAPIType(schema *docNode, depth int) string {
	if schema == nil || schema.kind != docMap || depth > 8 {
		return idlUnknown
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf", "$dynamicRef", "properties", "patternProperties"} {
		if openAPIGet(schema, key) != nil {
			return idlUnknown
		}
	}
	if extra := openAPIGet(schema, "additionalProperties"); extra != nil && extra.kind == docMap {
		return idlUnknown
	}
	if ref := openAPIGet(schema, "$ref"); ref != nil {
		last := ref.scalar[strings.LastIndexAny(ref.scalar, "/#")+1:]
		if ref.kind != docScalar || !openAPIName.MatchString(last) {
			return idlUnknown
		}
		if openAPIGet(schema, "type") == nil {
			return "#" + last
		}
		words := openAPIWords(schema, depth)
		if words == idlUnknown {
			return idlUnknown
		}
		return "#" + last + "&" + words
	}
	return openAPIWords(schema, depth)
}

// openAPIWords is the type that the type word or words of a schema declare.
func openAPIWords(schema *docNode, depth int) string {
	declared := openAPIGet(schema, "type")
	if declared == nil {
		return idlUnknown
	}
	list := []*docNode{declared}
	if declared.kind == docSeq {
		list = declared.items
	}
	format := ""
	if f := openAPIGet(schema, "format"); f != nil && f.kind == docScalar && slices.Contains(openAPIFormats, f.scalar) {
		format = ":" + f.scalar
	}
	words := []string{}
	for _, item := range list {
		word := item.scalar
		if item.kind == docNull {
			word = "null"
		}
		if !slices.Contains(openAPITypeWords, word) {
			return idlUnknown
		}
		items := openAPIGet(schema, "items")
		switch {
		case word == "array" && items != nil:
			word = "array<" + openAPIType(items, depth+1) + ">"
		case word != "array" && word != "null":
			word += format
		}
		words = append(words, word)
	}
	if len(words) == 0 {
		return idlUnknown
	}
	slices.Sort(words)
	return strings.Join(slices.Compact(words), "|")
}
