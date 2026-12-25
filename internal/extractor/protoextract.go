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
	nodes, reason := protoNodes(service, relPath, def, reason)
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

func protoNodes(service, relPath string, def *proto.Proto, reason string) ([]core.SymbolNode, string) {
	pkg := pkgFromPath(relPath)
	var nodes []core.SymbolNode
	if def == nil {
		return nodes, reason
	}

	proto.Walk(
		def,
		proto.WithMessage(func(m *proto.Message) {
			nodes = append(nodes, core.SymbolNode{
				Service:  service,
				Package:  pkg,
				Name:     m.Name,
				Kind:     core.KindProtoMessage,
				FilePath: relPath,
				Line:     m.Position.Line,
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
				Tier:     core.TierVerified,
			})
		}),
		proto.WithRPC(func(r *proto.RPC) {
			nodes = append(nodes, core.SymbolNode{
				Service:   service,
				Package:   pkg,
				Name:      r.Name,
				Kind:      core.KindProtoRPC,
				FilePath:  relPath,
				Line:      r.Position.Line,
				Signature: r.RequestType + " -> " + r.ReturnsType,
				Tier:      core.TierVerified,
			})
		}),
		proto.WithEnum(func(e *proto.Enum) {
			nodes = append(nodes, core.SymbolNode{
				Service:  service,
				Package:  pkg,
				Name:     e.Name,
				Kind:     core.KindProtoEnum,
				FilePath: relPath,
				Line:     e.Position.Line,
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
