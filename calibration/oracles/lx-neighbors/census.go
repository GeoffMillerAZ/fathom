package main

import (
	"bytes"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	scippb "github.com/geoffmilleraz/fathom/third_party/scip"
)

// Counts is one index's census (LX-45, "Count before build"). Pairs are
// (caller definition, callee definition) as the native index resolves them;
// sites are the call occurrences behind them.
type Counts struct {
	Documents int `json:"documents"`
	Defs      int `json:"definitions"`

	// N_native: resolved call pairs whose callee is defined in the index and
	// whose caller is a definition enclosing the call (definition grain).
	NNative int `json:"n_native"`
	// N_same: pairs with a call written bare whose callee is the one
	// definition of that name in the caller's file.
	NSame int `json:"n_same"`
	// N_imp: pairs whose callee, outside the caller's file, is the one
	// definition of the written name in the files (Go: the packages) the
	// caller's file imports directly: the modules its import statements
	// name, as the index resolves them (import truth from the oracle).
	NImp int `json:"n_imp"`
	// NImpReexport is N_imp with an imported name's own defining file
	// counted as imported too (the index follows a re-export to the
	// definition): reported beside the floor, never instead of it.
	NImpReexport int `json:"n_imp_through_reexports"`

	Sites     int `json:"sites"`
	SitesSame int `json:"sites_same"`
	SitesImp  int `json:"sites_imp"`
	SitesBare int `json:"sites_bare"`

	// The rest of N_native, by why neither rule took it.
	PairsSameFileQualified int `json:"pairs_same_file_qualified_only"`
	PairsSameFileAmbiguous int `json:"pairs_same_file_ambiguous"`
	PairsImportedAmbiguous int `json:"pairs_imported_ambiguous"`
	PairsNotImported       int `json:"pairs_cross_file_not_imported"`
	PairsNameDiffers       int `json:"pairs_written_name_differs"`

	// Outside the floor (note "Count before build" 6).
	SitesTopLevel   int `json:"sites_no_enclosing_definition"`
	SitesLocal      int `json:"sites_callee_local"`
	SitesExternal   int `json:"sites_callee_outside_index"`
	SitesBlind      int `json:"sites_oracle_blind"`
	ImportEdges     int `json:"import_edges"`
	ReexportEdges   int `json:"import_edges_through_reexports"`
	FilesImporting  int `json:"files_with_import_edges"`
	DefsWithoutSpan int `json:"definitions_without_enclosing_range"`
}

// Lang carries one language family's lexical rules: what an import
// statement looks like (the oracle's references inside one are its import
// truth), what call syntax may sit between a name and its `(`, and the
// comment and string syntax the oracle-blind scan skips.
type Lang struct {
	Name      string
	ByPackage bool // Go: imports name packages (directories), not files
	importRE  *regexp.Regexp
	generics  byte // '<' TypeScript, '[' Go, 0 none
	nonNull   bool // TypeScript `f!(`, `f?.(`; Rust's macro `m!(`
	hashLine  bool // `#` starts a comment (Python)
	keywords  map[string]bool
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// LangFor is the census rule set of a ring 1 language the lane measures.
func LangFor(name string) (Lang, bool) {
	switch name {
	case "go":
		return Lang{Name: name, ByPackage: true, generics: '[',
			importRE: regexp.MustCompile(`^\s*import\b`),
			keywords: words("if for switch return func go defer select case range else chan map struct interface type var const package import")}, true
	case "python":
		return Lang{Name: name, hashLine: true,
			importRE: regexp.MustCompile(`^\s*(from\s+\S+\s+import\b|import\s)`),
			keywords: words("if elif while for return def class and or not in is lambda with assert yield await print except raise del global nonlocal")}, true
	case "typescript", "javascript":
		return Lang{Name: name, generics: '<', nonNull: true,
			importRE: regexp.MustCompile(`^\s*(import\b|export\s+(\*|\{|type\s*\{)[^;]*\bfrom\b)|\brequire\s*\(\s*['"]`),
			keywords: words("if for while switch return function catch typeof new delete void await yield super import export class extends in of instanceof")}, true
	case "rust":
		// `name!(` is a macro invocation, which the Rust dialect records as a
		// call; rust-analyzer references the macro by its name there.
		return Lang{Name: name, generics: 0, nonNull: true,
			importRE: regexp.MustCompile(`^\s*(pub(\([^)]*\))?\s+)?(use\b|mod\s+\w+\s*;)`),
			keywords: words("if for while match return fn loop in as move unsafe impl where let mut ref")}, true
	}
	return Lang{}, false
}

type rng [4]int32

func rangeOf(r []int32) (rng, bool) {
	switch len(r) {
	case 3:
		return rng{r[0], r[1], r[0], r[2]}, true
	case 4:
		return rng{r[0], r[1], r[2], r[3]}, true
	}
	return rng{}, false
}

func (o rng) contains(i rng) bool {
	le := func(l1, c1, l2, c2 int32) bool { return l1 < l2 || (l1 == l2 && c1 <= c2) }
	return le(o[0], o[1], i[0], i[1]) && le(i[2], i[3], o[2], o[3])
}

type defn struct {
	sym  string
	name string
	enc  rng
	has  bool
}

type doc struct {
	path  string
	lines [][]byte
	utf16 bool
	defs  []defn
}

// col converts an index column on line to a byte offset.
func (d *doc) col(line []byte, c int32) int {
	if !d.utf16 || utf8Ascii(line) {
		return int(c)
	}
	var units int32
	for i := 0; i < len(line); {
		if units >= c {
			return i
		}
		r, n := utf8.DecodeRune(line[i:])
		units += int32(len(utf16.Encode([]rune{r})))
		i += n
	}
	return len(line)
}

func utf8Ascii(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// textAt is the source written at a single-line range, and its byte span.
func (d *doc) textAt(r rng) (string, int, int, bool) {
	if r[0] != r[2] || int(r[0]) >= len(d.lines) {
		return "", 0, 0, false
	}
	line := d.lines[r[0]]
	s, e := d.col(line, r[1]), d.col(line, r[3])
	if s < 0 || e > len(line) || s > e {
		return "", 0, 0, false
	}
	return string(line[s:e]), s, e, true
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (i > 0 && c >= '0' && c <= '9') || c >= 0x80) {
			return false
		}
	}
	return true
}

// calledAfter reports whether the text after a name (from byte e on its
// line) is call syntax: optional generic arguments, TypeScript's `!` or
// `?.`, then `(`.
func (l Lang) calledAfter(line []byte, e int) bool {
	rest := bytes.TrimLeft(line[e:], " \t")
	if l.nonNull {
		rest = bytes.TrimPrefix(rest, []byte("!"))
		rest = bytes.TrimPrefix(rest, []byte("?."))
	}
	if l.generics != 0 && len(rest) > 0 && rest[0] == l.generics {
		closer := byte('>')
		if l.generics == '[' {
			closer = ']'
		}
		depth := 0
		for i, c := range rest {
			if c == l.generics {
				depth++
			} else if c == closer {
				depth--
				if depth == 0 {
					rest = bytes.TrimLeft(rest[i+1:], " \t")
					break
				}
			}
		}
	}
	return len(rest) > 0 && rest[0] == '('
}

// qualifiedBefore reports whether the name starting at byte s is written
// after a selector: `.`, `?.`, `->` or `::` (E3 form).
func qualifiedBefore(line []byte, s int) bool {
	pre := bytes.TrimRight(line[:s], " \t")
	return bytes.HasSuffix(pre, []byte(".")) || bytes.HasSuffix(pre, []byte("->")) || bytes.HasSuffix(pre, []byte("::"))
}

// importLines marks the lines of a document that belong to an import
// statement: a line the language's import pattern matches, continued
// through an open parenthesis or brace (Go's `import (`, a multi-line
// TypeScript or Python import list, a Rust use tree).
func (l Lang) importLines(lines [][]byte) map[int]bool {
	out := map[int]bool{}
	for i := 0; i < len(lines); i++ {
		if !l.importRE.Match(lines[i]) {
			continue
		}
		depth := 0
		for j := i; j < len(lines); j++ {
			out[j] = true
			for _, c := range lines[j] {
				switch c {
				case '(', '{':
					depth++
				case ')', '}':
					depth--
				}
			}
			if depth <= 0 {
				i = j
				break
			}
		}
	}
	return out
}

type pairKey struct{ caller, callee string }

type pairInfo struct {
	calleeInFile, bare, same, imp, impRe, sameAmbiguous, impAmbiguous, nameDiffers bool
}

// Census counts one index against its subject's source. src reads a
// subject-relative path (nil when unreadable).
func Census(idx *scippb.Index, src func(string) []byte, l Lang) Counts {
	var c Counts
	docs := make([]*doc, 0, len(idx.GetDocuments()))
	allDefDocs := map[string]map[string]bool{} // global symbol -> documents defining it
	defName2 := map[string]string{}            // counted symbol -> its name
	byDocName := map[string]map[string]map[string]bool{}
	byPkgName := map[string]map[string]map[string]bool{}
	for _, d := range idx.GetDocuments() {
		raw := src(d.GetRelativePath())
		dd := &doc{path: d.GetRelativePath(), lines: bytes.Split(raw, []byte("\n")),
			utf16: d.GetPositionEncoding() == scippb.PositionEncoding_UTF16CodeUnitOffsetFromLineStart}
		seen := map[string]bool{}
		for _, o := range d.GetOccurrences() {
			if o.GetSymbolRoles()&int32(scippb.SymbolRole_Definition) == 0 {
				continue
			}
			sym := o.GetSymbol()
			if _, _, ok := parseSymbol(sym); !ok {
				continue
			}
			if allDefDocs[sym] == nil {
				allDefDocs[sym] = map[string]bool{}
			}
			allDefDocs[sym][dd.path] = true
			name, ok := defName(sym)
			if !ok || seen[sym] {
				continue
			}
			seen[sym] = true
			e, has := rangeOf(o.GetEnclosingRange())
			if !has {
				c.DefsWithoutSpan++
			}
			dd.defs = append(dd.defs, defn{sym: sym, name: name, enc: e, has: has})
			defName2[sym] = name
			add3(byDocName, dd.path, name, sym)
			add3(byPkgName, packageOf(sym), name, sym)
		}
		c.Defs += len(dd.defs)
		docs = append(docs, dd)
	}
	c.Documents = len(docs)
	sort.Slice(docs, func(i, j int) bool { return docs[i].path < docs[j].path })
	byPath := map[string]*scippb.Document{}
	for _, d := range idx.GetDocuments() {
		byPath[d.GetRelativePath()] = d
	}

	pairs := map[pairKey]*pairInfo{}
	for _, dd := range docs {
		occs := byPath[dd.path].GetOccurrences()
		impLines := l.importLines(dd.lines)
		imported := map[string]bool{} // documents, or Go packages, an import statement names
		reexp := map[string]bool{}    // and the documents defining the names it imports
		at := map[[2]int32]bool{}
		for _, o := range occs {
			r, ok := rangeOf(o.GetRange())
			if !ok {
				continue
			}
			at[[2]int32{r[0], r[1]}] = true
			if o.GetSymbolRoles()&int32(scippb.SymbolRole_Definition) != 0 {
				continue
			}
			isImport := o.GetSymbolRoles()&int32(scippb.SymbolRole_Import) != 0 || impLines[int(r[0])]
			if !isImport {
				continue
			}
			sym := o.GetSymbol()
			if l.ByPackage {
				if p := packageOf(sym); p != "" && allDefDocs[sym] != nil {
					imported[p] = true
				}
				continue
			}
			_, named := defName(sym)
			for g := range allDefDocs[sym] {
				if g == dd.path {
					continue
				}
				reexp[g] = true
				if !named { // a module symbol: the file the statement names
					imported[g] = true
				}
			}
		}
		if l.ByPackage {
			// A Go file's own package is no import.
			for _, df := range dd.defs {
				delete(imported, packageOf(df.sym))
				break
			}
			reexp = imported
		}
		for g := range imported {
			reexp[g] = true
		}
		c.ImportEdges += len(imported)
		c.ReexportEdges += len(reexp)
		if len(imported) > 0 {
			c.FilesImporting++
		}
		for _, o := range occs {
			r, ok := rangeOf(o.GetRange())
			if !ok || o.GetSymbolRoles()&int32(scippb.SymbolRole_Definition) != 0 || impLines[int(r[0])] {
				continue
			}
			text, s, e, ok := dd.textAt(r)
			if !ok || !isIdent(text) || !l.calledAfter(dd.lines[r[0]], e) {
				continue
			}
			sym := o.GetSymbol()
			if strings.HasPrefix(sym, "local ") {
				c.SitesLocal++
				continue
			}
			calleeName, counted := defName2[sym]
			if !counted {
				c.SitesExternal++
				continue
			}
			caller := innermost(dd.defs, r)
			if caller == "" {
				c.SitesTopLevel++
				continue
			}
			c.Sites++
			k := pairKey{caller, sym}
			p := pairs[k]
			if p == nil {
				p = &pairInfo{}
				pairs[k] = p
			}
			bare := !qualifiedBefore(dd.lines[r[0]], s)
			if bare {
				c.SitesBare++
				p.bare = true
			}
			inFile := allDefDocs[sym][dd.path]
			p.calleeInFile = p.calleeInFile || inFile
			if text != calleeName {
				p.nameDiffers = true
			}
			if inFile {
				named := byDocName[dd.path][text]
				if bare && len(named) == 1 && named[sym] {
					p.same = true
					c.SitesSame++
				} else if bare && len(named) > 1 {
					p.sameAmbiguous = true
				}
				continue
			}
			cands, candsRe := named(imported, byDocName, byPkgName, l.ByPackage, text), named(reexp, byDocName, byPkgName, l.ByPackage, text)
			if len(cands) == 1 && cands[sym] {
				p.imp = true
				c.SitesImp++
			} else if cands[sym] {
				p.impAmbiguous = true
			}
			if len(candsRe) == 1 && candsRe[sym] {
				p.impRe = true
			}
		}
		c.SitesBlind += l.blind(dd.lines, at)
	}
	for _, p := range pairs {
		c.NNative++
		if p.impRe && !p.same {
			c.NImpReexport++
		}
		switch {
		case p.same:
			c.NSame++
		case p.imp:
			c.NImp++
		case p.calleeInFile && !p.bare:
			c.PairsSameFileQualified++
		case p.calleeInFile && p.sameAmbiguous:
			c.PairsSameFileAmbiguous++
		case p.impAmbiguous:
			c.PairsImportedAmbiguous++
		case p.nameDiffers:
			c.PairsNameDiffers++
		case !p.calleeInFile:
			c.PairsNotImported++
		default:
			c.PairsNameDiffers++
		}
	}
	return c
}

// named is the set of definitions with the written name across the
// imported documents (or Go packages).
func named(from map[string]bool, byDoc, byPkg map[string]map[string]map[string]bool, byPackage bool, text string) map[string]bool {
	out := map[string]bool{}
	for g := range from {
		src := byDoc[g]
		if byPackage {
			src = byPkg[g]
		}
		for s := range src[text] {
			out[s] = true
		}
	}
	return out
}

func add3(m map[string]map[string]map[string]bool, a, b, s string) {
	if m[a] == nil {
		m[a] = map[string]map[string]bool{}
	}
	if m[a][b] == nil {
		m[a][b] = map[string]bool{}
	}
	m[a][b][s] = true
}

// innermost is the symbol of the narrowest definition whose enclosing range
// holds r ("" when none does).
func innermost(defs []defn, r rng) string {
	best, bestSym := rng{}, ""
	for _, d := range defs {
		if !d.has || !d.enc.contains(r) {
			continue
		}
		if bestSym == "" || best.contains(d.enc) && best != d.enc || (best == d.enc && d.sym < bestSym) {
			best, bestSym = d.enc, d.sym
		}
	}
	return bestSym
}

// blind counts the identifiers written as a call (`name(`) outside comments
// and strings at which the index records no occurrence: calls the oracle
// cannot judge (an approximate lexical count, reported outside the floor).
func (l Lang) blind(lines [][]byte, at map[[2]int32]bool) int {
	n := 0
	inBlock, inTriple := false, ""
	for li, line := range lines {
		code := make([]byte, len(line))
		copy(code, line)
		for i := 0; i < len(code); {
			switch {
			case inBlock:
				if bytes.HasPrefix(code[i:], []byte("*/")) {
					inBlock = false
					code[i], code[i+1] = ' ', ' '
					i += 2
					continue
				}
				code[i] = ' '
				i++
				continue
			case inTriple != "":
				if bytes.HasPrefix(code[i:], []byte(inTriple)) {
					for k := 0; k < 3; k++ {
						code[i+k] = ' '
					}
					inTriple = ""
					i += 3
					continue
				}
				code[i] = ' '
				i++
				continue
			}
			ch := code[i]
			switch {
			case l.hashLine && ch == '#', !l.hashLine && bytes.HasPrefix(code[i:], []byte("//")):
				for k := i; k < len(code); k++ {
					code[k] = ' '
				}
				i = len(code)
			case !l.hashLine && bytes.HasPrefix(code[i:], []byte("/*")):
				inBlock = true
				code[i], code[i+1] = ' ', ' '
				i += 2
			case l.hashLine && (bytes.HasPrefix(code[i:], []byte(`"""`)) || bytes.HasPrefix(code[i:], []byte(`'''`))):
				inTriple = string(code[i : i+3])
				for k := 0; k < 3; k++ {
					code[i+k] = ' '
				}
				i += 3
			case ch == '"' || ch == '\'' || ch == '`':
				j := i + 1
				for j < len(code) && code[j] != ch {
					if code[j] == '\\' {
						j++
					}
					j++
				}
				for k := i; k < len(code) && k <= j; k++ {
					code[k] = ' '
				}
				i = j + 1
			default:
				i++
			}
		}
		for i := 0; i < len(code); {
			if !isIdentStart(code[i]) || (i > 0 && isIdentCont(code[i-1])) {
				i++
				continue
			}
			j := i
			for j < len(code) && isIdentCont(code[j]) {
				j++
			}
			w := string(code[i:j])
			if !l.keywords[w] && l.calledAfter(code, j) && !at[[2]int32{int32(li), int32(i)}] && utf8Ascii(line[:i]) {
				n++
			}
			i = j
		}
	}
	return n
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentCont(c byte) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }
