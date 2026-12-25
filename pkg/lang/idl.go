package lang

import (
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// idlSymbols maps a dotted IDL surface entity, a nested message or an rpc, to
// the symbol declared at its line. A key two symbols share names neither.
func idlSymbols(symbols []Symbol, facts []extractor.DocFact) map[string]Symbol {
	shared := map[string]int{}
	for _, s := range symbols {
		shared[s.Key]++
	}
	out := map[string]Symbol{}
	for _, f := range facts {
		if f.Key != "idl.type" && f.Key != "idl.operation" {
			continue
		}
		dot := strings.LastIndexByte(f.Entity, '.')
		if dot < 0 {
			continue
		}
		for _, s := range symbols {
			if s.Line == f.Line && s.Name == f.Entity[dot+1:] && strings.HasPrefix(s.Kind, "Proto") && shared[s.Key] == 1 {
				out[f.Entity] = s
			}
		}
	}
	return out
}
