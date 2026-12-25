package extractor

import (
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
//   - idl.operation on an rpc or on "METHOD path": declared
//   - idl.unread: why the facts of an entity may be short
//
// A default, an example and any other value is never read into a fact.
const (
	idlType      = "idl.type"
	idlField     = "idl.field."
	idlOperation = "idl.operation"
	idlUnread    = "idl.unread"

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
	nodes, incomplete, err := p.ExtractReport(service, relPath, src)
	res := DocResult{Nodes: nodes, Incomplete: incomplete}
	if err != nil || incomplete != "" {
		return res, err
	}
	def, err := proto.NewParser(strings.NewReader(string(src))).Parse()
	if err != nil || def == nil {
		return res, nil // ExtractReport parsed these bytes or refused them
	}
	protoSurface(&res, "", def.Elements, false)
	sortObsData(&res)
	return res, nil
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
	field := func(name string, required bool, options []*proto.Option, line int) {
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
			field(strings.ToLower(e.Name), e.Required, nil, e.Position.Line)
			declare(qualify(e.Name), e.Elements, e.Position.Line)
			protoSurface(res, qualify(e.Name), e.Elements, unsure)
		case *proto.NormalField:
			field(e.Name, e.Required, e.Options, e.Position.Line)
		case *proto.MapField:
			field(e.Name, false, e.Options, e.Position.Line)
		case *proto.Oneof:
			for _, member := range e.Elements {
				switch m := member.(type) {
				case *proto.OneOfField:
					field(m.Name, false, m.Options, m.Position.Line)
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
		if openAPIHasProperties(property, map[*docNode]bool{}) {
			addIDL(res, name, idlUnread, "nested", property.line)
		}
	})
}
