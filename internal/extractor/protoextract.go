package extractor

import (
	"bytes"
	"sort"

	"github.com/emicklei/proto"
	"github.com/geoffmilleraz/fathom/internal/core"
)

// ProtoExtractor implements Extractor for Protocol Buffer (.proto) files using
// github.com/emicklei/proto for real AST parsing. It emits:
//   - KindProtoMessage for each message definition
//   - KindProtoService for each service definition
//   - KindProtoRPC    for each RPC method (Signature = "RequestType -> ReturnsType")
//   - KindProtoEnum   for each enum definition
//
// A nested message or enum and an rpc are named by their enclosing names
// (protoScopedName).
//
// Constructs the parser refuses and that declare nothing are blanked first
// (blankProtoConstructs). Parsing is best-effort: on error the extractor returns whatever nodes were
// collected before the failure, never a non-nil error.
type ProtoExtractor struct{}

// NewProtoExtractor returns a new ProtoExtractor.
func NewProtoExtractor() *ProtoExtractor { return &ProtoExtractor{} }

// Extract parses Protocol Buffer source bytes and returns SymbolNodes.
// Output is sorted by Line then Name for determinism.
func (p *ProtoExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	nodes, _, err := p.ExtractReport(service, relPath, src)
	return nodes, err
}

// ExtractReport is Extract and, when the file could not be parsed, the reason
// (ReportingExtractor).
func (p *ProtoExtractor) ExtractReport(service, relPath string, src []byte) ([]core.SymbolNode, string, error) {
	def, reason := parseProto(src)
	nodes, reason := protoNodes(service, relPath, src, def, reason)
	return nodes, reason, nil
}

// parseProto is the one read of a .proto file, for the symbols and the surface.
// A reason says the file was not read whole.
func parseProto(src []byte) (*proto.Proto, string) {
	if why := protoRefusal(src); why != "" {
		return nil, why
	}
	def, err := proto.NewParser(bytes.NewReader(blankProtoConstructs(src))).Parse()
	if err != nil {
		return def, incompleteReason("proto parse", err)
	}
	return def, ""
}

func protoNodes(service, relPath string, src []byte, def *proto.Proto, reason string) ([]core.SymbolNode, string) {
	pkg := pkgFromPath(relPath)
	var nodes []core.SymbolNode
	if def == nil {
		return nodes, reason
	}
	endLine := protoDeclEnds(src)

	proto.Walk(
		def,
		proto.WithMessage(func(m *proto.Message) {
			nodes = append(nodes, core.SymbolNode{
				Service:  service,
				Package:  pkg,
				Name:     protoScopedName(m),
				Kind:     core.KindProtoMessage,
				FilePath: relPath,
				Line:     m.Position.Line,
				EndLine:  endLine(m.Position.Offset),
				Tier:     core.TierVerified,
			})
		}),
		proto.WithService(func(s *proto.Service) {
			nodes = append(nodes, core.SymbolNode{
				Service:  service,
				Package:  pkg,
				Name:     s.Name,
				Kind:     core.KindProtoService,
				FilePath: relPath,
				Line:     s.Position.Line,
				EndLine:  endLine(s.Position.Offset),
				Tier:     core.TierVerified,
			})
		}),
		proto.WithRPC(func(r *proto.RPC) {
			nodes = append(nodes, core.SymbolNode{
				Service:   service,
				Package:   pkg,
				Name:      protoScopedName(r),
				Kind:      core.KindProtoRPC,
				FilePath:  relPath,
				Line:      r.Position.Line,
				EndLine:   endLine(r.Position.Offset),
				Signature: r.RequestType + " -> " + r.ReturnsType,
				Tier:      core.TierVerified,
			})
		}),
		proto.WithEnum(func(e *proto.Enum) {
			nodes = append(nodes, core.SymbolNode{
				Service:  service,
				Package:  pkg,
				Name:     protoScopedName(e),
				Kind:     core.KindProtoEnum,
				FilePath: relPath,
				Line:     e.Position.Line,
				EndLine:  endLine(e.Position.Offset),
				Tier:     core.TierVerified,
			})
		}),
	)

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Line != nodes[j].Line {
			return nodes[i].Line < nodes[j].Line
		}
		return nodes[i].Name < nodes[j].Name
	})
	return nodes, reason
}

// protoScopedName is the name a message, enum or rpc is keyed by: the names of
// the messages, groups and service that enclose it, joined with dots, as in a
// descriptor's full name without the package. An extend block is no scope, and
// its own node keeps the written name.
func protoScopedName(node proto.Visitee) string {
	var name string
	var parent proto.Visitee
	switch n := node.(type) {
	case *proto.Message:
		if n.IsExtend {
			return n.Name
		}
		name, parent = n.Name, n.Parent
	case *proto.Enum:
		name, parent = n.Name, n.Parent
	case *proto.RPC:
		name, parent = n.Name, n.Parent
	}
	for {
		switch p := parent.(type) {
		case *proto.Message:
			if !p.IsExtend {
				name = p.Name + "." + name
			}
			parent = p.Parent
		case *proto.Group:
			name, parent = p.Name+"."+name, p.Parent
		case *proto.Oneof:
			parent = p.Parent
		case *proto.Service:
			name, parent = p.Name+"."+name, p.Parent
		default:
			return name
		}
	}
}

// protoDeclEnds returns a lookup from the byte offset of a declaration's first
// word to the line its source ends on: the brace that closes its body, or an
// rpc's ";". It answers 0 when src does not close the declaration. It reads the
// original bytes, whose offsets blankProtoConstructs keeps.
func protoDeclEnds(src []byte) func(offset int) int {
	tokens := protoTokens(src)
	closes := map[int]int{} // token index of "{" -> of its "}"
	var open []int
	for i, t := range tokens {
		switch t.text {
		case "{":
			open = append(open, i)
		case "}":
			if n := len(open); n > 0 {
				closes[open[n-1]] = i
				open = open[:n-1]
			}
		}
	}
	var newlines []int
	for i, b := range src {
		if b == '\n' {
			newlines = append(newlines, i)
		}
	}
	line := func(i int) int { return sort.SearchInts(newlines, tokens[i].start) + 1 }
	return func(offset int) int {
		i := sort.Search(len(tokens), func(i int) bool { return tokens[i].start >= offset })
		if i == len(tokens) || tokens[i].start != offset {
			return 0
		}
		rpc := tokens[i].text == "rpc"
		for j := i + 1; j < len(tokens); j++ {
			switch tokens[j].text {
			case "{":
				if end, ok := closes[j]; ok {
					return line(end)
				}
				return 0
			case ";":
				if rpc {
					return line(j)
				}
				return 0
			case "}":
				return 0
			}
		}
		return 0
	}
}
