package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

type input struct {
	Pool    string `json:"pool"`
	Path    string `json:"path"`
	Dialect string `json:"dialect"`
	Abs     string `json:"abs"`
}

type binding struct {
	Pool         string `json:"pool"`
	Path         string `json:"path"`
	SourceSHA256 string `json:"source_sha256"`
	Verified     bool   `json:"verified"`
}

type bindingSet struct {
	Memberships int       `json:"memberships"`
	Verified    int       `json:"verified"`
	Mismatches  int       `json:"mismatches"`
	Rows        []binding `json:"rows"`
}

type result struct {
	Pool         string            `json:"pool"`
	Path         string            `json:"path"`
	SourceSHA256 string            `json:"source_sha256"`
	Symbols      []core.SymbolNode `json:"symbols"`
}

type candidate struct {
	Pool         string `json:"pool"`
	Path         string `json:"path"`
	Dialect      string `json:"dialect"`
	SourceSHA256 string `json:"source_sha256"`
	Name         string `json:"name"`
	StartByte    int    `json:"start_byte"`
	EndByte      int    `json:"end_byte"`
}

type keywordSite struct {
	Pool         string `json:"pool"`
	Path         string `json:"path"`
	Name         string `json:"name"`
	StartByte    int    `json:"start_byte"`
	SourceSHA256 string `json:"source_sha256"`
	Keyword      string `json:"keyword"`
	KeywordStart int    `json:"keyword_start_byte"`
	KeywordEnd   int    `json:"keyword_end_byte"`
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "ordinary-kinds" {
		writeOrdinaryKinds(os.Args[2])
		return
	}
	if len(os.Args) == 6 && os.Args[1] == "candidate-keywords" {
		writeCandidateKeywords(os.Args[2], os.Args[3], os.Args[4], os.Args[5])
		return
	}
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: replay_symbols <input-manifest.json> <source-bindings.json> <output.jsonl> | ordinary-kinds <output.json> | candidate-keywords <input-manifest.json> <source-bindings.json> <candidates.jsonl> <keywords.jsonl>")
		os.Exit(2)
	}
	var inputs []input
	mustJSON(os.Args[1], &inputs)
	selected := make([]input, 0, 7331)
	for _, row := range inputs {
		if row.Dialect == "typescript" || row.Dialect == "tsx" {
			selected = append(selected, row)
		}
	}
	var bindings bindingSet
	mustJSON(os.Args[2], &bindings)
	if len(selected) != 7331 || len(bindings.Rows) != 7331 || bindings.Memberships != 7331 {
		fatalf("frozen TypeScript/TSX membership count mismatch: input=%d bindings=%d declared=%d", len(selected), len(bindings.Rows), bindings.Memberships)
	}
	want := make(map[string]string, len(bindings.Rows))
	for _, row := range bindings.Rows {
		key := row.Pool + "\x00" + row.Path
		if !row.Verified || row.SourceSHA256 == "" || want[key] != "" {
			fatalf("invalid or duplicate source binding in %s", row.Pool)
		}
		want[key] = row.SourceSHA256
	}
	e, err := extractor.NewTSExtractor("typescript")
	if err != nil {
		fatalf("create TypeScript extractor: %v", err)
	}
	defer e.Close()
	out, err := os.Create(os.Args[3])
	if err != nil {
		fatalf("create output: %v", err)
	}
	defer out.Close()
	w := bufio.NewWriterSize(out, 1<<20)
	for _, row := range selected {
		key := row.Pool + "\x00" + row.Path
		expected, ok := want[key]
		if !ok {
			fatalf("missing source binding in %s", row.Pool)
		}
		src, err := os.ReadFile(row.Abs)
		if err != nil {
			fatalf("read frozen source in %s: %v", row.Pool, err)
		}
		sum := sha256.Sum256(src)
		got := hex.EncodeToString(sum[:])
		if got != expected {
			fatalf("frozen source digest mismatch in %s", row.Pool)
		}
		symbols, err := e.Extract("lx53c", row.Path, src)
		if err != nil {
			fatalf("extract frozen source in %s: %v", row.Pool, err)
		}
		sort.SliceStable(symbols, func(i, j int) bool {
			a, b := symbols[i], symbols[j]
			if a.Line != b.Line {
				return a.Line < b.Line
			}
			if a.Name != b.Name {
				return a.Name < b.Name
			}
			if a.Kind != b.Kind {
				return a.Kind < b.Kind
			}
			if a.EndLine != b.EndLine {
				return a.EndLine < b.EndLine
			}
			return a.Signature < b.Signature
		})
		if err := json.NewEncoder(w).Encode(result{Pool: row.Pool, Path: row.Path, SourceSHA256: got, Symbols: symbols}); err != nil {
			fatalf("write replay: %v", err)
		}
	}
	if err := w.Flush(); err != nil {
		fatalf("flush replay: %v", err)
	}
	fmt.Printf("memberships=%d\n", len(selected))
}

func writeCandidateKeywords(manifestPath, bindingsPath, candidatesPath, outputPath string) {
	var inputs []input
	mustJSON(manifestPath, &inputs)
	manifest := make(map[string]input, 7331)
	for _, row := range inputs {
		if row.Dialect != "typescript" && row.Dialect != "tsx" {
			continue
		}
		key := row.Pool + "\x00" + row.Path
		if _, exists := manifest[key]; exists {
			fatalf("duplicate frozen manifest membership")
		}
		manifest[key] = row
	}
	var bindings bindingSet
	mustJSON(bindingsPath, &bindings)
	if len(manifest) != 7331 || bindings.Memberships != 7331 || len(bindings.Rows) != 7331 || bindings.Verified != 7331 || bindings.Mismatches != 0 {
		fatalf("frozen TypeScript/TSX source bindings are incomplete")
	}
	sourceHashes := make(map[string]string, len(bindings.Rows))
	for _, row := range bindings.Rows {
		key := row.Pool + "\x00" + row.Path
		if !row.Verified || row.SourceSHA256 == "" || sourceHashes[key] != "" {
			fatalf("invalid or duplicate frozen source binding")
		}
		sourceHashes[key] = row.SourceSHA256
	}
	if len(sourceHashes) != len(manifest) {
		fatalf("frozen source binding membership count mismatch")
	}

	candidateFile, err := os.Open(candidatesPath)
	if err != nil {
		fatalf("open candidate receipt: %v", err)
	}
	defer candidateFile.Close()
	candidates := make([]candidate, 0, 87)
	scanner := bufio.NewScanner(candidateFile)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(scanner.Bytes(), &fields); err != nil {
			fatalf("decode candidate receipt row: %v", err)
		}
		if _, ok := fields["start_byte"]; !ok {
			continue
		}
		var row candidate
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			fatalf("decode candidate site: %v", err)
		}
		candidates = append(candidates, row)
	}
	if err := scanner.Err(); err != nil {
		fatalf("read candidate receipt: %v", err)
	}
	if len(candidates) != 87 {
		fatalf("candidate receipt count mismatch: %d", len(candidates))
	}

	ctx := context.Background()
	entryPoints := map[string]string{
		"typescript": "tree_sitter_typescript",
		"tsx":        "tree_sitter_tsx",
	}
	parsers := make(map[string]*tsengine.Parser, len(entryPoints))
	queries := make(map[string]*tsengine.Query, len(entryPoints))
	const queryText = `(ambient_declaration
	[(lexical_declaration) @declaration
	 (variable_declaration) @declaration])`
	for dialect, entryPoint := range entryPoints {
		parser, err := tsengine.NewParser(ctx, "typescript", entryPoint)
		if err != nil {
			fatalf("create native %s parser: %v", dialect, err)
		}
		parsers[dialect] = parser
		query, err := parser.CompileQuery(queryText)
		if err != nil {
			fatalf("compile ambient declaration query: %v", err)
		}
		queries[dialect] = query
	}
	defer func() {
		for _, query := range queries {
			query.Close()
		}
		for _, parser := range parsers {
			_ = parser.Close()
		}
	}()

	groups := make(map[string][]candidate)
	for _, row := range candidates {
		key := row.Pool + "\x00" + row.Path
		file, ok := manifest[key]
		if !ok || file.Dialect != row.Dialect || sourceHashes[key] != row.SourceSHA256 {
			fatalf("candidate does not bind to frozen source")
		}
		groups[key] = append(groups[key], row)
	}
	out, err := os.Create(outputPath)
	if err != nil {
		fatalf("create keyword receipt: %v", err)
	}
	defer out.Close()
	w := bufio.NewWriterSize(out, 64*1024)
	groupKeys := make([]string, 0, len(groups))
	for key := range groups {
		groupKeys = append(groupKeys, key)
	}
	sort.Strings(groupKeys)
	for _, key := range groupKeys {
		sites := groups[key]
		sort.Slice(sites, func(i, j int) bool { return sites[i].StartByte < sites[j].StartByte })
		file := manifest[key]
		source, err := os.ReadFile(file.Abs)
		if err != nil {
			fatalf("read frozen candidate source: %v", err)
		}
		sum := sha256.Sum256(source)
		if hex.EncodeToString(sum[:]) != sourceHashes[key] {
			fatalf("candidate source digest mismatch")
		}
		parser, query := parsers[file.Dialect], queries[file.Dialect]
		tree, err := parser.Parse(source)
		if err != nil {
			fatalf("parse frozen candidate source: %v", err)
		}
		matches, err := query.Run(tree)
		if err != nil {
			tree.Close()
			fatalf("query ambient declaration nodes: %v", err)
		}
		declarations := make([]tsengine.Node, 0, len(matches))
		for _, match := range matches {
			for _, capture := range match.Captures {
				if capture.Name == "declaration" {
					declarations = append(declarations, capture.Node)
				}
			}
		}
		for _, site := range sites {
			nameBytes := []byte(site.Name)
			if site.StartByte < 0 || site.EndByte != site.StartByte+len(nameBytes) || site.EndByte > len(source) || string(source[site.StartByte:site.EndByte]) != site.Name {
				tree.Close()
				fatalf("candidate name does not match source span")
			}
			keyword := ""
			keywordStart := -1
			for _, declaration := range declarations {
				if declaration.StartByte <= uint32(site.StartByte) && uint32(site.StartByte) < declaration.EndByte {
					declarationText := declaration.Text(source)
					fields := strings.Fields(declarationText)
					if len(fields) == 0 {
						tree.Close()
						fatalf("ambient declaration has no keyword")
					}
					if keyword != "" {
						tree.Close()
						fatalf("candidate belongs to multiple ambient declarations")
					}
					keyword = fields[0]
					keywordStart = int(declaration.StartByte)
				}
			}
			if keyword != "const" && keyword != "let" && keyword != "var" {
				tree.Close()
				fatalf("candidate has no native ambient variable declaration keyword")
			}
			keywordEnd := keywordStart + len(keyword)
			if keywordStart < 0 || keywordEnd > len(source) || string(source[keywordStart:keywordEnd]) != keyword {
				tree.Close()
				fatalf("native keyword span does not match source bytes")
			}
			receipt := keywordSite{Pool: site.Pool, Path: site.Path, Name: site.Name, StartByte: site.StartByte, SourceSHA256: site.SourceSHA256, Keyword: keyword, KeywordStart: keywordStart, KeywordEnd: keywordEnd}
			if err := json.NewEncoder(w).Encode(receipt); err != nil {
				tree.Close()
				fatalf("write keyword receipt: %v", err)
			}
		}
		tree.Close()
	}
	if err := w.Flush(); err != nil {
		fatalf("flush keyword receipt: %v", err)
	}
	fmt.Printf("candidate-keywords=%d source-files=%d\n", len(candidates), len(groups))
}

func writeOrdinaryKinds(path string) {
	e, err := extractor.NewTSExtractor("typescript")
	if err != nil {
		fatalf("create TypeScript extractor: %v", err)
	}
	defer e.Close()
	source := []byte("const OrdinaryConst = 1;\nlet OrdinaryLet = 2;\nvar OrdinaryVar = 3;\n")
	symbols, err := e.Extract("lx53c-control", "ordinary.ts", source)
	if err != nil {
		fatalf("extract ordinary keyword controls: %v", err)
	}
	names := map[string]string{
		"OrdinaryConst": "const",
		"OrdinaryLet":   "let",
		"OrdinaryVar":   "var",
	}
	kinds := map[string]*string{"const": nil, "let": nil, "var": nil}
	for _, symbol := range symbols {
		keyword, ok := names[symbol.Name]
		if !ok {
			continue
		}
		kind := string(symbol.Kind)
		kinds[keyword] = &kind
	}
	out, err := os.Create(path)
	if err != nil {
		fatalf("create ordinary kind receipt: %v", err)
	}
	defer out.Close()
	if err := json.NewEncoder(out).Encode(kinds); err != nil {
		fatalf("write ordinary kind receipt: %v", err)
	}
}

func mustJSON(path string, dst any) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		fatalf("decode %s: %v", path, err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
