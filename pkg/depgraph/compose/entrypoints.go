package compose

import (
	"bytes"
	"context"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
	"github.com/pelletier/go-toml/v2/unstable"
)

// The closed set of entry-point kinds.
const (
	EntryGoMain          = "go-main"
	EntryGoHandler       = "go-handler"
	EntryPythonMainGuard = "python-main-guard"
	EntryConsoleScript   = "console-script"
	EntryWorkflowJob     = "workflow-entry-job"
)

// EntryPoint is one place a program starts. Name is a script, job or handler
// name, empty where there is none. Conditional marks a Go main that a build
// constraint or file name may leave out of a build.
type EntryPoint struct {
	Kind        string `json:"kind"`
	Line        int    `json:"line"`
	Name        string `json:"name,omitempty"`
	Conditional bool   `json:"conditional,omitempty"`
}

// FileEntries is what one file declares. Unknown holds the reasons an entry
// point of this file may be missing.
type FileEntries struct {
	Path    string
	Entries []EntryPoint
	Unknown []string
}

// FindEntryPoints reads the entry points of tree: Go mains, standard-library
// mux registrations, Python __main__ guards, console-script declarations and
// GitHub Actions jobs that need no other job. Workflows come from
// tree.Results, so the tree must be read with a kind that reads sources.
// Only files with an entry or a gap are returned, in path order. Provisional.
func FindEntryPoints(ctx context.Context, fsys fs.FS, tree Tree, maxFileBytes int64) []FileEntries {
	results := map[string]view.FileResult{}
	for _, r := range tree.Results {
		results[r.Path] = r
	}
	out := []FileEntries{}
	for _, p := range tree.Inventory {
		var read func(context.Context, string, []byte) ([]EntryPoint, []string)
		switch base := path.Base(p); {
		case strings.HasPrefix(p, ".github/workflows/") && path.Dir(p) == ".github/workflows" && (path.Ext(p) == ".yml" || path.Ext(p) == ".yaml"):
			read = func(_ context.Context, _ string, src []byte) ([]EntryPoint, []string) {
				return workflowEntries(results[p], src)
			}
		case path.Ext(p) == ".go":
			read = goEntries
		case path.Ext(p) == ".py" && base != "setup.py":
			read = pythonEntries
		case base == "setup.py":
			read = setupPyEntries
		case base == "setup.cfg":
			read = setupCfgEntries
		case base == "pyproject.toml":
			read = pyprojectEntries
		default:
			continue
		}
		file := FileEntries{Path: p}
		if src, ok := readEntrySource(ctx, fsys, p, maxFileBytes); ok {
			file.Entries, file.Unknown = read(ctx, p, src)
		} else {
			file.Unknown = []string{"not read"}
		}
		slices.SortFunc(file.Entries, func(a, b EntryPoint) int {
			if a.Line != b.Line {
				return a.Line - b.Line
			}
			return strings.Compare(a.Kind+"\x00"+a.Name, b.Kind+"\x00"+b.Name)
		})
		slices.Sort(file.Unknown)
		file.Unknown = slices.Compact(file.Unknown)
		if len(file.Entries) > 0 || len(file.Unknown) > 0 {
			out = append(out, file)
		}
	}
	return out
}

func readEntrySource(ctx context.Context, fsys fs.FS, name string, limit int64) ([]byte, bool) {
	if ctx.Err() != nil {
		return nil, false
	}
	// A symlink or other special file is never opened.
	if info, err := fs.Stat(fsys, name); err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, limit+1))
	return src, err == nil && int64(len(src)) <= limit
}

func workflowEntries(r view.FileResult, src []byte) ([]EntryPoint, []string) {
	switch {
	case r.Err != "" || r.Result.Skipped != "" || r.Result.Incomplete || r.Result.SyntaxErrorCount > 0 || r.Result.Dialect != "github-actions":
		return nil, []string{"workflow not read in full"}
	case r.Result.Structure != nil:
		return nil, []string{"workflow structure not accepted"}
	case bytes.Contains(src, []byte("<<:")):
		return nil, []string{"a merge key may add needs"}
	}
	needs := map[string]bool{}
	for _, ref := range r.Result.References {
		if ref.Edge == "needs" {
			needs[ref.From] = true
		}
	}
	var out []EntryPoint
	for _, s := range r.Result.Symbols {
		if s.Kind == "GHAJob" && !needs[s.Key] {
			out = append(out, EntryPoint{Kind: EntryWorkflowJob, Line: s.Line, Name: s.Name})
		}
	}
	return out, nil
}

var pythonGuard = regexp.MustCompile(`(?m)^if[ \t(]+(?:__name__[ \t]*==[ \t]*["']__main__["']|["']__main__["'][ \t]*==[ \t]*__name__)[ \t)]*:`)

// __name__ compared or matched, where "__main__" may sit on another line.
var pythonNameTest = regexp.MustCompile(`__name__[ \t)]*(?:==|!=|in\b|not\b|is\b|\\)|(?:==|!=|\bin|\bis|\bmatch)[ \t(]+__name__\b`)

func pythonEntries(ctx context.Context, name string, src []byte) ([]EntryPoint, []string) {
	if !bytes.Contains(src, []byte("__main__")) {
		return nil, nil
	}
	lexical := view.ReadLexicalSpans(ctx, name, src, lang.Result{Dialect: "python"})
	if lexical.Reason != "" {
		return nil, []string{"python source not read: " + lexical.Reason}
	}
	code := func(at int) bool {
		return slices.ContainsFunc(lexical.Spans, func(s view.LexicalSpan) bool {
			return s.Class == "code" && s.Start <= at && at < s.End
		})
	}
	var out []EntryPoint
	matched := map[int]bool{}
	for _, m := range pythonGuard.FindAllIndex(src, -1) {
		if code(m[0]) {
			line := 1 + bytes.Count(src[:m[0]], []byte("\n"))
			matched[line] = true
			out = append(out, EntryPoint{Kind: EntryPythonMainGuard, Line: line})
		}
	}
	// A line that tests __name__ in another form may still be a guard.
	offset, line := 0, 0
	for text := range bytes.Lines(src) {
		line++
		at := bytes.Index(text, []byte("__name__"))
		if !matched[line] && at >= 0 && code(offset+at) &&
			(bytes.Contains(text, []byte("__main__")) || pythonNameTest.Match(text)) {
			return out, []string{"a __main__ test in a form that is not read"}
		}
		offset += len(text)
	}
	return out, nil
}

func setupPyEntries(ctx context.Context, name string, src []byte) ([]EntryPoint, []string) {
	out, unknown := pythonEntries(ctx, name, src)
	if bytes.Contains(src, []byte("entry_points")) || bytes.Contains(src, []byte("console_scripts")) {
		unknown = append(unknown, "setup.py declares entry points in code")
	}
	return out, unknown
}

func setupCfgEntries(_ context.Context, _ string, src []byte) (out []EntryPoint, unknown []string) {
	section, inScripts, line := "", false, 0
	for raw := range strings.Lines(string(src)) {
		line++
		text := strings.TrimSpace(raw)
		if text == "" || text[0] == '#' || text[0] == ';' {
			continue
		}
		indented := raw[0] == ' ' || raw[0] == '\t'
		if !indented && text[0] == '[' {
			section, inScripts = text, false
			continue
		}
		if section != "[options.entry_points]" && section != "[options]" {
			continue
		}
		key, value, assigned := strings.Cut(text, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case !indented && section == "[options]":
			if key == "entry_points" {
				unknown = append(unknown, "entry points are not declared in their own section")
			}
		case !indented:
			inScripts = key == "console_scripts" || key == "gui_scripts"
			if inScripts && value != "" {
				unknown = append(unknown, "console scripts in a form that is not read")
			}
		case inScripts && assigned:
			out = append(out, EntryPoint{Kind: EntryConsoleScript, Line: line, Name: key})
		}
	}
	return out, unknown
}

func pyprojectEntries(_ context.Context, _ string, src []byte) (out []EntryPoint, unknown []string) {
	var p unstable.Parser
	p.Reset(src)
	keys := func(n *unstable.Node) (parts []string, line int) {
		for it := n.Key(); it.Next(); {
			if line == 0 {
				line = p.Shape(it.Node().Raw).Start.Line
			}
			parts = append(parts, string(it.Node().Data))
		}
		return parts, line
	}
	seen := map[string]bool{}
	add := func(full []string, line int) {
		for _, table := range [][]string{{"project", "scripts"}, {"project", "gui-scripts"}, {"tool", "poetry", "scripts"}} {
			if len(full) > len(table) && slices.Equal(full[:len(table)], table) {
				name := full[len(table)]
				if id := strings.Join(table, ".") + "." + name; !seen[id] {
					seen[id] = true
					out = append(out, EntryPoint{Kind: EntryConsoleScript, Line: line, Name: name})
				}
			}
		}
	}
	var walk func(prefix []string, n *unstable.Node)
	walk = func(prefix []string, n *unstable.Node) {
		parts, line := keys(n)
		full := append(slices.Clone(prefix), parts...)
		if value := n.Value(); value.Kind == unstable.InlineTable {
			for it := value.Children(); it.Next(); {
				walk(full, it.Node())
			}
			// A poetry script may be a table itself.
			if len(full) == 4 {
				add(full, line)
			}
			return
		}
		if slices.Equal(full, []string{"project", "dynamic"}) {
			for it := n.Value().Children(); it.Next(); {
				if v := string(it.Node().Data); v == "scripts" || v == "gui-scripts" {
					unknown = append(unknown, "scripts are declared dynamic")
				}
			}
		}
		add(full, line)
	}
	var table []string
	for p.NextExpression() {
		switch n := p.Expression(); n.Kind {
		case unstable.Table, unstable.ArrayTable:
			var line int
			table, line = keys(n)
			if len(table) == 4 {
				add(table, line)
			}
		case unstable.KeyValue:
			walk(table, n)
		}
	}
	if p.Error() != nil {
		return nil, []string{"parse error"}
	}
	return out, unknown
}

// File name suffixes that the go tool reads as a build constraint.
var goPlatforms = strings.Fields("aix android darwin dragonfly freebsd illumos ios js linux netbsd openbsd plan9 solaris wasip1 windows " +
	"386 amd64 arm arm64 loong64 mips mips64 mips64le mipsle ppc64 ppc64le riscv64 s390x wasm")

func goConditional(name string, file *ast.File) bool {
	stem := strings.TrimSuffix(path.Base(name), ".go")
	if i := strings.LastIndex(stem, "_"); i >= 0 && slices.Contains(goPlatforms, stem[i+1:]) {
		return true
	}
	for _, group := range file.Comments {
		for _, c := range group.List {
			if c.Pos() < file.Package && (constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text)) {
				return true
			}
		}
	}
	return slices.ContainsFunc(file.Imports, func(i *ast.ImportSpec) bool { return i.Path.Value == `"C"` })
}

func goEntries(_ context.Context, name string, src []byte) (out []EntryPoint, unknown []string) {
	// The go tool ignores these names.
	if base := path.Base(name); strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".") {
		return nil, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, []string{"parse error"}
	}
	line := func(n ast.Node) int { return fset.PositionFor(n.Pos(), false).Line }
	if file.Name.Name == "main" && !strings.HasSuffix(name, "_test.go") {
		for _, decl := range file.Decls {
			if f, ok := decl.(*ast.FuncDecl); ok && f.Recv == nil && f.Name.Name == "main" {
				out = append(out, EntryPoint{Kind: EntryGoMain, Line: line(f), Conditional: goConditional(name, file)})
			}
		}
	}
	pkg := ""
	for _, imp := range file.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == "net/http" {
			pkg = "http"
			if imp.Name != nil {
				pkg = imp.Name.Name
			}
		}
	}
	mux := stdMux(pkg)
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "HandleFunc" && (sel.Sel.Name != "Handle" || pkg == "") {
			return true
		}
		if !mux(sel.X) {
			unknown = append(unknown, "a registration on a receiver whose type was not read")
			return true
		}
		handler := call.Args[1]
		if wrap, ok := handler.(*ast.CallExpr); ok && len(wrap.Args) == 1 {
			if f, ok := wrap.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "HandlerFunc" {
				handler = wrap.Args[0]
			}
		}
		out = append(out, EntryPoint{Kind: EntryGoHandler, Line: line(call), Name: dottedName(handler)})
		return true
	})
	return out, unknown
}

// stdMux reports whether an expression is provably the net/http package, its
// default mux or a ServeMux declared in this file. pkg is the import name.
func stdMux(pkg string) func(ast.Expr) bool {
	member := func(e ast.Expr, name string) bool {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != name {
			return false
		}
		x, ok := sel.X.(*ast.Ident)
		return ok && pkg != "" && x.Name == pkg && x.Obj == nil
	}
	isType := func(e ast.Expr) bool {
		if star, ok := e.(*ast.StarExpr); ok {
			e = star.X
		}
		return member(e, "ServeMux")
	}
	isValue := func(e ast.Expr) bool {
		if call, ok := e.(*ast.CallExpr); ok {
			return member(call.Fun, "NewServeMux")
		}
		if unary, ok := e.(*ast.UnaryExpr); ok {
			e = unary.X
		}
		lit, ok := e.(*ast.CompositeLit)
		return ok && isType(lit.Type) || member(e, "DefaultServeMux")
	}
	return func(e ast.Expr) bool {
		if isValue(e) {
			return true
		}
		id, ok := e.(*ast.Ident)
		if !ok {
			return false
		}
		if id.Obj == nil {
			return pkg != "" && id.Name == pkg
		}
		switch d := id.Obj.Decl.(type) {
		case *ast.Field:
			return isType(d.Type)
		case *ast.ValueSpec:
			i := slices.IndexFunc(d.Names, func(n *ast.Ident) bool { return n.Name == id.Name })
			return isType(d.Type) || i >= 0 && i < len(d.Values) && isValue(d.Values[i])
		case *ast.AssignStmt:
			for i, lhs := range d.Lhs {
				if n, ok := lhs.(*ast.Ident); ok && n.Name == id.Name && len(d.Lhs) == len(d.Rhs) {
					return isValue(d.Rhs[i])
				}
			}
		}
		return false
	}
}

func dottedName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		if head := dottedName(x.X); head != "" {
			return head + "." + x.Sel.Name
		}
	}
	return ""
}
