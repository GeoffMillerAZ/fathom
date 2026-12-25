package view

import (
	"bytes"
	"cmp"
	"encoding/json"
	"go/scanner"
	"go/token"
	pathpkg "path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Unknown reasons of SymbolTrace: a closed set.
const (
	TraceNoEqualTokens = "no-equal-tokens" // no symbol of the new tree is equal
	TraceTie           = "tie"             // more than one holder of the body and signature
	TraceNoBody        = "no-body"         // the declaration has no body value
	TraceNoFingerprint = "no-fingerprint"  // the signature or context value is absent
	TraceUnreadFile    = "unread-file"     // a file of the dialect was not read in full
	TraceOutsideName   = "outside-name"    // JavaScript: may read a name bound outside itself
	TraceModuleSystem  = "module-system"   // JavaScript: CommonJS or ESM differs or is unknown

	// Reasons only a rename in one file gives.
	TraceBodyTooSmall = "body-too-small" // short bodies repeat by chance
	TraceNamesItself  = "names-itself"   // the declaration uses its old or new name
	TraceNoTokenCount = "no-token-count" // the body token count is absent
	TraceNoSource     = "no-source"      // the file's bytes were not supplied
)

// minRenameTokens is the fewest body tokens a rename is claimed for.
const minRenameTokens = 20

// SymbolTrace says which Go, Python and JavaScript symbols moved between files
// of two trees, and which Go and Python symbols changed their name inside one.
// It never reads a symbol as deleted. ListUnmeasured names the files of other
// code dialects, whose symbols it does not compare.
type SymbolTrace struct {
	// Same and Changed count symbols their file still declares. Uncompared
	// counts those with a value absent on either side.
	Same       int          `json:"same"`
	Changed    int          `json:"changed"`
	Uncompared int          `json:"uncompared"`
	Moved      []SymbolMove `json:"moved"`
	// Renamed is null when renames were not traced.
	Renamed []SymbolMove    `json:"renamed"`
	Unknown []SymbolUnknown `json:"unknown"`
	// Unread names what was not read in full. Symbols only there are not listed.
	Unread []SymbolUnread `json:"unread"`
}

// SymbolPosition is one declaration: its identity and where it is.
type SymbolPosition struct {
	Identity DeltaIdentity `json:"identity"`
	Path     string        `json:"path"`
	Line     int           `json:"line"`
	EndLine  int           `json:"end_line"`
}

// SymbolMove claims equal tokens in another file, or under another name in one
// file, never intent.
type SymbolMove struct {
	From SymbolPosition `json:"from"`
	To   SymbolPosition `json:"to"`
}

// SymbolUnknown is a symbol gone from its old file with no proven new place.
type SymbolUnknown struct {
	From   SymbolPosition `json:"from"`
	Reason string         `json:"reason"`
}

// SymbolUnread is a path of one side, "old" or "new", that was not read.
type SymbolUnread struct {
	Side   string `json:"side"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// traceDecl is a declaration's name within one file. A move across Go packages
// or Python modules changes the owner scope and Key, so neither is compared.
// A method's receiver or class is part of Name.
type traceDecl struct{ path, dialect, kind, name string }

type traceTokens struct{ dialect, body, signature string }

type traceSymbol struct {
	at                       SymbolPosition
	body, signature, context string
	shape                    string // the signature without the declared name
	count                    int    // body tokens, zero when not read
	within                   string // the declarations around it, outermost first
	// closed is false for a JavaScript declaration that may read a name bound
	// outside itself, unsourced is true when its file's bytes did not answer
	// that, and module is its CommonJS or ESM setting.
	closed, unsourced bool
	module            string
}

func (s traceSymbol) decl() traceDecl {
	return traceDecl{s.at.Path, s.at.Identity.Dialect, s.at.Identity.Kind, s.at.Identity.Name}
}

func (s traceSymbol) tokens() traceTokens {
	return traceTokens{s.at.Identity.Dialect, s.body, s.signature}
}

func (s traceSymbol) comparable() bool {
	return s.body != "" && s.signature != "" && s.context != ""
}

func (s traceSymbol) equal(o traceSymbol) bool {
	return s.body == o.body && s.signature == o.signature && s.context == o.context
}

// traceShape is what a rename keeps within one file.
type traceShape struct{ path, dialect, body, shape string }

func (s traceSymbol) shaped() traceShape {
	return traceShape{s.at.Path, s.at.Identity.Dialect, s.body, s.shape}
}

// owner is the module or package, the receiver or class before the name, and
// the declarations around it, which a nested function's name leaves out.
func (s traceSymbol) owner() [3]string {
	name := s.at.Identity.Name
	return [3]string{s.at.Identity.Owner, name[:max(strings.LastIndexByte(name, '.'), 0)], s.within}
}

type traceSide struct {
	shapes  map[traceShape]int
	symbols []traceSymbol
	decls   map[traceDecl][]traceSymbol
	holders map[traceTokens][]traceSymbol
}

// TraceRenamedSymbols traces the symbols of old that their file in new no
// longer declares: moves first, then the ones the same file declares under a new
// name. Each side is the reading of a whole tree, unread paths included. A
// rename and a JavaScript move need the Src of the changed files, and a
// JavaScript move reads the module type from the Src of package.json.
func TraceRenamedSymbols(old, new []FileResult) SymbolTrace {
	out, before, after := traceMoved(old, new)
	out.traceRenames(before, after, old, new)
	return out
}

func traceMoved(old, new []FileResult) (SymbolTrace, traceSide, traceSide) {
	out := SymbolTrace{Moved: []SymbolMove{}, Unknown: []SymbolUnknown{}, Unread: []SymbolUnread{}}
	blocked := map[string]bool{}
	before := out.readSide("old", old, blocked)
	after := out.readSide("new", new, blocked)
	for decl, from := range before.decls {
		out.compareInPlace(from, after.decls[decl])
	}
	for _, s := range before.symbols {
		if len(after.decls[s.decl()]) != 0 {
			continue
		}
		reason := ""
		holders := after.holders[s.tokens()]
		match := slices.IndexFunc(holders, func(o traceSymbol) bool {
			return o.at.Identity.Kind == s.at.Identity.Kind && o.at.Identity.Name == s.at.Identity.Name && o.context == s.context
		})
		switch {
		case blocked[s.at.Identity.Dialect]:
			reason = TraceUnreadFile
		case s.signature == "" || s.context == "":
			reason = TraceNoFingerprint
		case s.body == "":
			reason = TraceNoBody
		case match < 0:
			reason = TraceNoEqualTokens
		case len(holders) != 1 || len(before.holders[s.tokens()]) != 1:
			reason = TraceTie
		case s.unsourced || holders[match].unsourced:
			reason = TraceNoSource
		case !s.closed || !holders[match].closed:
			reason = TraceOutsideName
		case s.module != holders[match].module || s.module == moduleUnknown:
			reason = TraceModuleSystem
		}
		if reason != "" {
			out.Unknown = append(out.Unknown, SymbolUnknown{From: s.at, Reason: reason})
			continue
		}
		out.Moved = append(out.Moved, SymbolMove{From: s.at, To: holders[match].at})
	}
	slices.SortFunc(out.Moved, func(a, b SymbolMove) int { return compareSymbolPosition(a.From, b.From) })
	slices.SortFunc(out.Unknown, func(a, b SymbolUnknown) int { return compareSymbolPosition(a.From, b.From) })
	slices.SortFunc(out.Unread, compareSymbolUnread)
	return out, before, after
}

func (out *SymbolTrace) traceRenames(before, after traceSide, old, new []FileResult) {
	out.Renamed = []SymbolMove{}
	gone := map[SymbolPosition]traceSymbol{}
	for _, s := range before.symbols {
		gone[s.at] = s
	}
	// The symbols their file did not declare before.
	added := map[string][]traceSymbol{}
	for _, s := range after.symbols {
		if len(before.decls[s.decl()]) == 0 {
			added[s.at.Path] = append(added[s.at.Path], s)
		}
	}
	sources := [2]map[string][]byte{{}, {}}
	for side, files := range [2][]FileResult{old, new} {
		for _, file := range files {
			sources[side][file.Path] = file.Src
		}
	}
	out.Unknown = slices.DeleteFunc(out.Unknown, func(u SymbolUnknown) bool {
		s := gone[u.From]
		// JavaScript names are not read, so no rename is claimed for them.
		if u.Reason != TraceNoEqualTokens || s.at.Identity.Dialect == "javascript" {
			return false
		}
		i := slices.IndexFunc(added[s.at.Path], func(o traceSymbol) bool {
			return o.body == s.body && (s.shape == "" || o.shape == s.shape) && o.context == s.context &&
				o.at.Identity.Dialect == s.at.Identity.Dialect && o.at.Identity.Kind == s.at.Identity.Kind && o.owner() == s.owner()
		})
		if i < 0 {
			return false
		}
		to := added[s.at.Path][i]
		reason := ""
		switch {
		case s.shape == "":
			reason = TraceNoFingerprint
		// Equal tokens the old tree already held may be a copy, not a new name.
		case before.shapes[s.shaped()] != 1 || after.shapes[s.shaped()] != 1 || len(before.holders[to.tokens()]) != 0:
			reason = TraceTie
		case s.count == 0 || to.count == 0:
			reason = TraceNoTokenCount
		case s.count < minRenameTokens:
			reason = TraceBodyTooSmall
		default:
			reason = namesItself(s, to, sources[0][s.at.Path], sources[1][to.at.Path])
		}
		if reason != "" {
			out.Unknown[slices.Index(out.Unknown, u)].Reason = reason
			return false
		}
		out.Renamed = append(out.Renamed, SymbolMove{From: s.at, To: to.at})
		return true
	})
	slices.SortFunc(out.Renamed, func(a, b SymbolMove) int { return compareSymbolPosition(a.From, b.From) })
}

// namesItself returns why the two declarations are not known to be free of
// their own names, empty when they are. The old name appears once, where it is
// declared, and the new name not at all. The new side mirrors this.
func namesItself(from, to traceSymbol, oldSrc, newSrc []byte) string {
	a := from.at.Identity.Name[strings.LastIndexByte(from.at.Identity.Name, '.')+1:]
	b := to.at.Identity.Name[strings.LastIndexByte(to.at.Identity.Name, '.')+1:]
	for _, side := range []struct {
		at         SymbolPosition
		src        []byte
		own, other string
	}{{from.at, oldSrc, a, b}, {to.at, newSrc, b, a}} {
		lines := bytes.SplitAfter(side.src, []byte("\n"))
		if side.src == nil || side.at.Line < 1 || side.at.EndLine < side.at.Line || side.at.EndLine > len(lines) {
			return TraceNoSource
		}
		words := codeWords(side.at.Identity.Dialect, bytes.Join(lines[side.at.Line-1:side.at.EndLine], nil))
		if words[side.own] > 1 || words[side.other] > 0 {
			return TraceNamesItself
		}
	}
	return ""
}

// codeWords counts the identifiers of a declaration outside its comments and
// plain strings.
func codeWords(dialect string, src []byte) map[string]int {
	words := map[string]int{}
	if dialect == "go" {
		var lex scanner.Scanner
		lex.Init(token.NewFileSet().AddFile("", -1, len(src)), src, nil, 0)
		for {
			switch _, t, text := lex.Scan(); t {
			case token.EOF:
				return words
			case token.IDENT:
				words[text]++
			}
		}
	}
	pythonCode(src, 0, false, words)
	return words
}

// pythonCode counts the words of the code from i into words. In the braces of a
// formatted string it returns after the closing one, else at the end of src.
// A formatted string may reuse its own quote there (Python 3.12).
func pythonCode(src []byte, i int, inBraces bool, words map[string]int) int {
	depth := 0
	for i < len(src) {
		switch c := src[i]; {
		case c == '#':
			for i < len(src) && src[i] != '\n' && src[i] != '\r' {
				i++
			}
			continue
		case c == '"' || c == '\'':
			i = pythonString(src, i, false, words)
			continue
		case c == '(' || c == '[' || c == '{':
			depth++
		case inBraces && depth == 0 && c == '}':
			return i + 1
		case inBraces && depth == 0 && c == ':':
			return pythonSpec(src, i+1, words)
		case c == ')' || c == ']' || c == '}':
			depth--
		default:
			if word := pythonWord.Find(src[i:]); word != nil {
				i += len(word)
				if i < len(src) && (src[i] == '"' || src[i] == '\'') {
					switch prefix := strings.ToLower(string(word)); prefix {
					case "r", "u", "b", "rb", "br", "f", "fr", "rf", "t", "tr", "rt":
						i = pythonString(src, i, strings.ContainsAny(prefix, "ft"), words)
						continue
					}
				}
				words[string(word)]++
				continue
			}
		}
		i++
	}
	return i
}

// pythonString returns the position after the string whose quote is at i.
func pythonString(src []byte, i int, formatted bool, words map[string]int) int {
	quote := src[i : i+1]
	if triple := bytes.Repeat(quote, 3); bytes.HasPrefix(src[i:], triple) {
		quote = triple
	}
	for i += len(quote); i < len(src); i++ {
		switch {
		case src[i] == '\\':
			// A backslash does not escape a brace.
			if !formatted || i+1 >= len(src) || src[i+1] != '{' && src[i+1] != '}' {
				i++
			}
		case bytes.HasPrefix(src[i:], quote):
			return i + len(quote)
		case formatted && src[i] == '{':
			if i+1 < len(src) && src[i+1] == '{' {
				i++
				continue
			}
			i = pythonCode(src, i+1, true, words) - 1
		}
	}
	return i
}

// pythonSpec reads a format spec, which is text apart from its own braces, and
// returns the position after the brace that ends it.
func pythonSpec(src []byte, i int, words map[string]int) int {
	for i < len(src) {
		switch src[i] {
		case '}':
			return i + 1
		case '{':
			i = pythonCode(src, i+1, true, words)
		default:
			i++
		}
	}
	return i
}

// A match that starts with a digit is a number, never a name.
var pythonWord = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_]+`)

// ListUnmeasured names as unread, on each side that holds it, every file the
// delta lists as changed, added, removed or moved that is of a code dialect
// the trace does not compare. A file is of one by its name or by the dialect
// that read it in old or new, the readings of the two trees. An unchanged file
// is not named.
func (out *SymbolTrace) ListUnmeasured(delta DeltaResult, old, new []FileResult) {
	read := map[[2]string]bool{}
	for side, files := range map[string][]FileResult{"old": old, "new": new} {
		for _, file := range files {
			read[[2]string{side, file.Path}] = uncomparedDialect(file.Result.Dialect)
		}
	}
	add := func(side, path string) {
		if !uncomparedName(path) && !read[[2]string{side, path}] {
			return
		}
		if !slices.ContainsFunc(out.Unread, func(u SymbolUnread) bool { return u.Side == side && u.Path == path }) {
			out.Unread = append(out.Unread, SymbolUnread{Side: side, Path: path, Reason: SkipUnmeasuredDialect})
		}
	}
	for _, entry := range delta.Entries {
		if entry.Old != nil {
			add("old", entry.Path)
		}
		if entry.New != nil {
			add("new", entry.Path)
		}
	}
	for _, move := range delta.Moves {
		add("old", move.From)
		add("new", move.To)
	}
	slices.SortFunc(out.Unread, compareSymbolUnread)
}

// uncomparedName says whether a file name is of a programming language other
// than Go, Python and JavaScript. Data, markup, style and configuration formats are not.
func uncomparedName(name string) bool {
	switch pathpkg.Base(name) {
	case "Rakefile", "Jenkinsfile", "Tiltfile", "Makefile", "makefile", "GNUmakefile", "CMakeLists.txt",
		"BUILD", "BUILD.bazel", "MODULE.bazel", "WORKSPACE", "WORKSPACE.bazel", "WORKSPACE.bzlmod",
		"vimrc", ".vimrc", "_vimrc", "gvimrc", ".gvimrc":
		return true
	}
	switch strings.ToLower(pathpkg.Ext(name)) {
	case ".adb", ".ads", ".astro", ".bash", ".sh", ".bzl", ".c", ".h", ".cc", ".cpp", ".cxx", ".hh", ".hpp", ".hxx",
		".cmake", ".cs", ".cu", ".cuh", ".dart", ".el", ".ex", ".exs", ".lisp", ".lsp", ".asd",
		".glsl", ".vert", ".frag", ".comp", ".geom", ".tesc", ".tese", ".rgen", ".rchit", ".rmiss", ".rahit",
		".rint", ".rcall", ".mesh", ".task", ".vsh", ".fsh", ".fs", ".hlsl", ".hlsli", ".fx", ".fxh",
		".gradle", ".groovy", ".ipynb", ".java", ".jenkinsfile",
		".kt", ".kts", ".lua", ".luau", ".m", ".mm", ".mk", ".make", ".nix", ".php", ".pl", ".pm", ".t",
		".ps1", ".psm1", ".psd1", ".r", ".rb", ".rake", ".ru", ".rego", ".rs", ".scala", ".sc", ".sol", ".sql",
		".svelte", ".swift", ".tcl", ".tk", ".tm", ".ts", ".tsx", ".mts", ".cts", ".vhd", ".vhdl", ".vim",
		".vue", ".wgsl":
		return true
	}
	return false
}

// uncomparedDialect says the same of the dialect that read a file, which also
// knows a script by its first line.
func uncomparedDialect(dialect string) bool {
	switch dialect {
	case "bash", "elixir", "perl", "powershell", "r", "ruby":
		return true
	}
	return false
}

func compareSymbolUnread(a, b SymbolUnread) int {
	return cmp.Or(cmp.Compare(a.Side, b.Side), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
}

func compareSymbolPosition(a, b SymbolPosition) int {
	x, y := a.Identity, b.Identity
	return cmp.Or(cmp.Compare(x.Dialect, y.Dialect), cmp.Compare(x.Name, y.Name), cmp.Compare(x.Kind, y.Kind),
		cmp.Compare(a.Path, b.Path), cmp.Compare(x.Occurrence, y.Occurrence))
}

// compareInPlace counts the declarations one file holds on both sides, equal
// ones first. An old one left over, of several with one name, is a tie.
func (out *SymbolTrace) compareInPlace(from, to []traceSymbol) {
	if len(to) == 0 {
		return
	}
	left := slices.Clone(to)
	var rest []traceSymbol
	for _, s := range from {
		i := slices.IndexFunc(left, func(o traceSymbol) bool { return s.comparable() && s.equal(o) })
		if i < 0 {
			rest = append(rest, s)
			continue
		}
		out.Same++
		left = slices.Delete(left, i, i+1)
	}
	for i, s := range rest {
		switch {
		case i >= len(left):
			out.Unknown = append(out.Unknown, SymbolUnknown{From: s.at, Reason: TraceTie})
		case s.comparable() && left[i].comparable():
			out.Changed++
		default:
			out.Uncompared++
		}
	}
}

// readSide indexes one tree and records the dialects it could not read in full.
func (out *SymbolTrace) readSide(side string, files []FileResult, blocked map[string]bool) traceSide {
	read := traceSide{shapes: map[traceShape]int{}, decls: map[traceDecl][]traceSymbol{}, holders: map[traceTokens][]traceSymbol{}}
	packages := packageTypes(files)
	for _, file := range files {
		if dialects, reason := traceUnread(file); len(dialects) != 0 {
			for _, dialect := range dialects {
				blocked[dialect] = true
			}
			out.Unread = append(out.Unread, SymbolUnread{Side: side, Path: file.Path, Reason: reason})
		}
		dialect := file.Result.Dialect
		if dialect != "go" && dialect != "python" && dialect != "javascript" {
			continue
		}
		symbols := file.Result.Symbols
		var selfContained []lang.SourceRange
		sourced := false
		if dialect == "javascript" && file.Src != nil {
			selfContained, sourced = extractor.ScriptSelfContained(file.Path, file.Src)
		}
		var counts []int
		if joins := file.Result.Joins; joins != nil && len(joins.BodyTokenCounts) == len(symbols) {
			counts = joins.BodyTokenCounts
		}
		order := make([]int, len(symbols))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(symbols[a].Line, symbols[b].Line) })
		var around []traceSymbol
		for _, i := range order {
			s := symbols[i]
			if s.Kind == "PythonModule" || s.Kind == "JSModule" {
				continue // the file itself, not a declaration
			}
			row := traceSymbol{
				at: SymbolPosition{
					Identity: DeltaIdentity{Dialect: dialect, Kind: s.Kind, Name: s.Name, Owner: s.Package},
					Path:     file.Path, Line: s.Line, EndLine: s.EndLine,
				},
				body: s.BodyFingerprint, signature: s.SignatureFingerprint, context: s.ContextFingerprint,
				shape:     s.SignatureShapeFingerprint,
				closed:    dialect != "javascript" || s.Node != nil && slices.Contains(selfContained, *s.Node),
				unsourced: dialect == "javascript" && !sourced,
			}
			if dialect == "javascript" {
				row.module = moduleSystem(file.Path, packages)
			}
			if counts != nil {
				row.count = counts[i]
			}
			if row.body != "" && row.shape != "" {
				read.shapes[row.shaped()]++
			}
			for len(around) > 0 && around[len(around)-1].at.EndLine < row.at.EndLine {
				around = around[:len(around)-1]
			}
			if len(around) > 0 {
				outer := around[len(around)-1]
				row.within = outer.within + "\x00" + outer.at.Identity.Name + "\x00" + strconv.Itoa(outer.at.Identity.Occurrence)
			}
			decl := row.decl()
			row.at.Identity.Occurrence = len(read.decls[decl]) + 1
			read.symbols = append(read.symbols, row)
			around = append(around, row)
			read.decls[decl] = append(read.decls[decl], row)
			if row.body != "" && row.signature != "" {
				read.holders[row.tokens()] = append(read.holders[row.tokens()], row)
			}
		}
	}
	return read
}

const moduleUnknown = "unknown"

// packageTypes is the module type of each directory that has a package.json.
func packageTypes(files []FileResult) map[string]string {
	out := map[string]string{}
	for _, file := range files {
		if pathpkg.Base(file.Path) == "package.json" {
			out[pathpkg.Dir(file.Path)] = cmp.Or(packageType(file.Src), moduleUnknown)
		}
	}
	return out
}

// packageType is how Node loads the .js files under a package.json, or "" when
// the file does not say it plainly or its bytes are absent.
func packageType(src []byte) string {
	var fields map[string]any
	if json.Unmarshal(src, &fields) != nil || fields == nil {
		return ""
	}
	switch fields["type"] {
	case "module":
		return "module"
	case nil, "commonjs":
		return "commonjs"
	}
	return ""
}

// moduleSystem says how a JavaScript path is loaded. The extension decides it
// for .mjs and .cjs, and the nearest package.json for the rest.
func moduleSystem(path string, packages map[string]string) string {
	switch strings.ToLower(pathpkg.Ext(path)) {
	case ".mjs":
		return "module"
	case ".cjs":
		return "commonjs"
	}
	for dir := pathpkg.Dir(path); ; dir = pathpkg.Dir(dir) {
		if typ, ok := packages[dir]; ok {
			return typ
		}
		if dir == "." || dir == "/" {
			return "commonjs"
		}
	}
}

// traceUnread names the dialects a file may hold unread declarations of, and
// why. A path the inventory or a limit left out follows the file move rule:
// only the root .git entry is known to hide nothing. A file too large to read
// is known by its extension. A Python stub declares and never defines, so one
// that is read, or too large to read, holds no symbol and hides none.
func traceUnread(file FileResult) ([]string, string) {
	var byName []string
	ext := strings.ToLower(pathpkg.Ext(file.Path))
	switch ext {
	case ".go":
		byName = []string{"go"}
	case ".py", ".pyi", ".pyw":
		byName = []string{"python"}
	case ".js", ".mjs", ".cjs", ".jsx":
		byName = []string{"javascript"}
	}
	if ext == ".pyi" && (file.Err == "" || file.Err == "file-byte-limit") {
		return nil, ""
	}
	all := []string{"go", "python", "javascript"}
	r := file.Result
	switch {
	case file.Err != "":
		switch {
		case file.Path == ".git":
			return nil, ""
		case byName != nil && byName[0] != "javascript":
			return byName, file.Err
		case file.Err == "file-byte-limit" && ext != "":
			return byName, file.Err
		}
		return all, file.Err
	case r.Skipped == "" && !r.Incomplete && r.SyntaxErrorCount == 0:
		return nil, ""
	}
	reason := cmp.Or(r.Skipped, "incomplete")
	switch {
	case r.Dialect == "go" || r.Dialect == "python" || r.Dialect == "javascript":
		return []string{r.Dialect}, reason
	case byName != nil:
		return byName, reason
	case r.Skipped == lang.SkipUnclassified || r.Skipped == lang.SkipBinary:
		return nil, "" // read, and no source of a traced dialect
	case r.Dialect == "" && ext == "":
		return all, reason
	}
	return nil, ""
}
