package view

import (
	"bytes"
	"context"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/pelletier/go-toml/v2/unstable"
)

// The reasons a .toml file has no tables. The set is closed.
const (
	TOMLRefused = "toml-refused" // the parser or its size and nesting guard refused the file
	TOMLUnread  = "toml-unread"  // the bytes could not be read again or parsed within the limits
)

const (
	tomlTableKind = "TOMLTable"
	tomlTableFile = "plain.toml-tables" // the name the table reader claims
)

// TOMLTableCandidate reports whether r, the read of the file at p, is one
// TOMLTables answers: a .toml file that was read.
func TOMLTableCandidate(p string, r lang.Result) bool {
	return r.Skipped == "" && strings.EqualFold(path.Ext(p), ".toml")
}

// TOMLTables returns r, a TOMLTableCandidate read of src, with one
// TOMLTable symbol per table and array table. A table is left out when a symbol
// of r starts on its header line and reaches its last line. A generic TOML symbol with no line is dropped.
// On a refusal r keeps its symbols, is Incomplete and holds the reason in Notes.
func TOMLTables(ctx context.Context, r lang.Result, src []byte) (lang.Result, string) {
	got, reason := readTOMLTables(ctx, src)
	if reason != "" {
		return TOMLTablesRefused(r, reason), reason
	}
	ends := map[int]int{} // by first line, the furthest last line of a symbol of r
	syms := []lang.Symbol{}
	for _, s := range r.Symbols {
		if s.Line < 1 && r.Dialect == "generic-toml" {
			continue
		}
		ends[s.Line] = max(ends[s.Line], s.EndLine)
		syms = append(syms, s)
	}
	for _, s := range got {
		if end, ok := ends[s.Line]; !ok || end < s.EndLine {
			syms = append(syms, s)
		}
	}
	r.Symbols = syms
	return r, ""
}

// TOMLTablesRefused returns r as a read that cannot say which table holds a line.
func TOMLTablesRefused(r lang.Result, reason string) lang.Result {
	r.Incomplete = true
	r.Notes = append(slices.Clone(r.Notes), reason)
	return r
}

type tomlReasonKey struct{}

// The tables are read through a Reader, so their names are withheld by the same
// rule as every other symbol name (pkg/lang/redact.go).
var tomlTableReader = sync.OnceValues(func() (*lang.Reader, error) {
	return lang.New(lang.WithExtractor(lang.Match{
		ID: "toml-tables", Kind: "tooling", Basenames: []string{tomlTableFile},
		Kinds: map[string]string{tomlTableKind: "section"},
	}, tomlTableExtractor{}))
})

type tomlTableExtractor struct{}

func (tomlTableExtractor) Extract(ctx context.Context, f lang.File) (lang.Extracted, error) {
	syms, reason := tomlTableSymbols(f.Src)
	if p, ok := ctx.Value(tomlReasonKey{}).(*string); ok {
		*p = reason
	}
	return lang.Extracted{Symbols: syms}, nil
}

func readTOMLTables(ctx context.Context, src []byte) ([]lang.Symbol, string) {
	reader, err := tomlTableReader()
	if err != nil {
		return nil, TOMLUnread
	}
	reason := TOMLUnread // stays when the reader never runs the extractor
	got, err := reader.Extract(context.WithValue(ctx, tomlReasonKey{}, &reason), lang.File{Path: tomlTableFile, Src: src})
	switch {
	case err != nil || got.Skipped != "":
		return nil, TOMLUnread
	case reason != "":
		return nil, reason
	case got.Incomplete:
		return nil, TOMLUnread
	}
	return got.Symbols, ""
}

// tomlTableSymbols returns every table and array table of src, from its header
// to the last written line before the next header, or none and the reason.
func tomlTableSymbols(src []byte) ([]lang.Symbol, string) {
	// The reader's guard and decoder refuse first: the walk below checks syntax
	// only, not a table or key written twice.
	if _, why, err := extractor.NewTOMLExtractor().ExtractReport("", "x.toml", src); why != "" || err != nil {
		return nil, TOMLRefused
	}
	var newlines []int
	for i := 0; ; i++ {
		n := bytes.IndexByte(src[i:], '\n')
		if n < 0 {
			break
		}
		i += n
		newlines = append(newlines, i)
	}
	line := func(offset int) int { return sort.SearchInts(newlines, offset) + 1 }

	var syms []lang.Symbol
	arrays := map[string]int{} // the elements written so far of each array table
	var p unstable.Parser
	p.Reset(src)
	for p.NextExpression() {
		e := p.Expression()
		switch e.Kind {
		case unstable.KeyValue:
			if len(syms) == 0 {
				continue // a key before any header is in no table
			}
			text := bytes.TrimRight(src[:e.Raw.Offset+e.Raw.Length], " \t\r\n")
			syms[len(syms)-1].EndLine = line(len(text) - 1)
		case unstable.Table, unstable.ArrayTable:
			name, at := "", 0
			for key := e.Key(); key.Next(); {
				part := key.Node()
				if at == 0 {
					at = line(int(part.Raw.Offset))
				}
				name = yamlKeyPath(name, string(part.Data))
				n, isArray := arrays[name]
				switch {
				case e.Kind == unstable.ArrayTable && key.IsLast():
					arrays[name] = n + 1
					name += "[" + strconv.Itoa(n) + "]"
				case isArray:
					name += "[" + strconv.Itoa(n-1) + "]"
				}
			}
			syms = append(syms, lang.Symbol{Name: name, Kind: tomlTableKind, Line: at, EndLine: at})
		}
	}
	if p.Error() != nil {
		return nil, TOMLRefused
	}
	return syms, ""
}
