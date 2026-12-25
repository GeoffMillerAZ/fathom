package change

import (
	"context"
	"errors"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// Why a function is not a task.
const (
	leftNoBody      = "no-body"
	leftGenerated   = "generated-file"
	leftCgo         = "cgo-package"
	leftConstrained = "build-constrained"
	leftAmbiguous   = "ambiguous-method"
	leftImportName  = "import-name-unknown"
	leftImportPath  = "import-path-unknown"
	leftUnread      = "package-not-read"
)

// TaskLimits bounds one ListMaskTasks. A zero field takes its default.
// Provisional.
type TaskLimits struct {
	Entries   int
	Files     int
	Bytes     int64
	FileBytes int64
}

// Span is the bytes [Start,End) of a file. Provisional.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// TaskImport is an import only the body of one task uses. Removing Span
// removes it. Provisional.
type TaskImport struct {
	Path string `json:"path"`
	Span
}

// MaskTask is a function whose name a test of its package uses. A use is a
// candidate and does not prove that the test checks the function. Provisional.
type MaskTask struct {
	Path    string       `json:"path"`
	Line    int          `json:"line"`
	Name    string       `json:"name"`
	Body    Span         `json:"body"`
	Tests   []string     `json:"tests"`
	Imports []TaskImport `json:"imports"`
}

// LeftOut is a function that is not listed, and why. Provisional.
type LeftOut struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// MaskTasks is the answer of ListMaskTasks. Skipped paths were not read, so
// the lists are lower bounds when it is not empty. Provisional.
type MaskTasks struct {
	Tasks     []MaskTask      `json:"tasks"`
	LeftOut   []LeftOut       `json:"left_out"`
	FilesRead int             `json:"files_read"`
	Skipped   []view.TreeSkip `json:"skipped"`
}

type goFile struct {
	path        string
	file        *ast.File
	test        bool
	constrained bool
}

type goDir struct {
	files  []goFile
	unread bool
}

// ListMaskTasks lists the functions under fsys that a Test function of the
// same directory names. It reads Go and go.mod files and writes nothing. It
// does not follow test helpers. A tree read in full that holds no Go file is
// skipped as no-go-file. Provisional.
func ListMaskTasks(ctx context.Context, fsys fs.FS, limits TaskLimits) (MaskTasks, error) {
	bounds := lang.DefaultTreeBounds()
	if limits.Entries == 0 {
		limits.Entries = bounds.Entries
	}
	if limits.Files == 0 {
		limits.Files = bounds.Files
	}
	if limits.Bytes == 0 {
		limits.Bytes = bounds.Bytes
	}
	if limits.FileBytes == 0 {
		limits.FileBytes = 4 << 20
	}
	out := MaskTasks{Tasks: []MaskTask{}, LeftOut: []LeftOut{}, Skipped: []view.TreeSkip{}}
	fset := token.NewFileSet()
	dirs, modules := map[string]*goDir{}, map[string]string{}
	entries, total := 0, int64(0)
	goSeen := false
	skip := func(name, reason string, subtree bool) {
		out.Skipped = append(out.Skipped, view.TreeSkip{Path: name, Reason: reason, Subtree: subtree})
		// An unread go.mod still ends the module above it.
		if !subtree && path.Base(name) == "go.mod" {
			modules[path.Dir(name)] = ""
		}
		if !subtree && strings.HasSuffix(name, ".go") {
			dirAt(dirs, path.Dir(name)).unread = true
		}
	}
	skipped := lang.SkippedFolders(ctx, pathrules.IgnoredDirs(fsys))
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if name == "." {
				return err
			}
			skip(name, "unreadable", d != nil && d.IsDir())
			return nil
		}
		if name == "." {
			return nil
		}
		if entries++; entries > limits.Entries {
			skip(name, "entry-limit", true)
			return fs.SkipAll
		}
		base := d.Name()
		// The go tool ignores these names.
		ignored := strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_")
		if d.IsDir() {
			if ignored || base == "testdata" || base == "vendor" {
				return fs.SkipDir
			}
			if skipped(name) {
				skip(name, lang.SkipFolder, true)
				return fs.SkipDir
			}
			return nil
		}
		if ignored || base != "go.mod" && !strings.HasSuffix(base, ".go") {
			return nil
		}
		goSeen = goSeen || base != "go.mod"
		if !d.Type().IsRegular() {
			skip(name, "not-regular", false)
			return nil
		}
		if out.FilesRead >= limits.Files {
			skip(name, "file-limit", false)
			return nil
		}
		src, reason := readBounded(fsys, name, min(limits.FileBytes, limits.Bytes-total))
		if reason != "" {
			skip(name, reason, false)
			return nil
		}
		out.FilesRead++
		total += int64(len(src))
		if base == "go.mod" {
			modules[path.Dir(name)] = modulePath(string(src))
			return nil
		}
		file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
		if err != nil {
			skip(name, "unparsed", false)
			return nil
		}
		dir := dirAt(dirs, path.Dir(name))
		dir.files = append(dir.files, goFile{
			path: name, file: file,
			test:        strings.HasSuffix(base, "_test.go"),
			constrained: constrained(base, file),
		})
		return nil
	})
	if err != nil {
		if ctx.Err() != nil {
			return MaskTasks{}, ctx.Err()
		}
		return MaskTasks{}, errors.New("cannot read the tree")
	}
	// An unread folder or a reached limit may hide a Go file, so only a full read says there is none.
	if !goSeen && !slices.ContainsFunc(out.Skipped, func(s view.TreeSkip) bool { return s.Reason != lang.SkipFolder }) {
		skip(".", "no-go-file", true)
	}
	for name, dir := range dirs {
		listDir(fset, dir, importPath(modules, name), &out)
	}
	slices.SortFunc(out.Tasks, func(a, b MaskTask) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Body.Start - b.Body.Start
	})
	slices.SortFunc(out.LeftOut, func(a, b LeftOut) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Name, b.Name)
	})
	slices.SortFunc(out.Skipped, func(a, b view.TreeSkip) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func dirAt(dirs map[string]*goDir, name string) *goDir {
	if dirs[name] == nil {
		dirs[name] = &goDir{}
	}
	return dirs[name]
}

func readBounded(fsys fs.FS, name string, limit int64) ([]byte, string) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, "unreadable"
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, limit+1))
	switch {
	case err != nil:
		return nil, "unreadable"
	case int64(len(src)) > limit:
		return nil, "byte-limit"
	case !utf8.Valid(src):
		return nil, "binary"
	}
	return src, ""
}

func modulePath(src string) string {
	for line := range strings.Lines(src) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			if unquoted, err := strconv.Unquote(fields[1]); err == nil {
				return unquoted
			}
			return fields[1]
		}
	}
	return ""
}

// importPath is the import path of dir under its nearest go.mod, or empty.
func importPath(modules map[string]string, dir string) string {
	for at := dir; ; at = path.Dir(at) {
		if module, ok := modules[at]; ok {
			if module == "" || at == dir {
				return module
			}
			if at == "." {
				return module + "/" + dir
			}
			return module + strings.TrimPrefix(dir, at)
		}
		if at == "." {
			return ""
		}
	}
}

var (
	knownOS = []string{
		"aix", "android", "darwin", "dragonfly", "freebsd", "illumos", "ios", "js", "linux",
		"netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows", "zos",
	}
	knownArch = []string{
		"386", "amd64", "arm", "arm64", "loong64", "mips", "mips64", "mips64le", "mipsle",
		"ppc64", "ppc64le", "riscv64", "s390x", "wasm",
	}
)

// constrained reports that some build leaves the file out.
func constrained(base string, file *ast.File) bool {
	parts := strings.Split(strings.TrimSuffix(strings.TrimSuffix(base, ".go"), "_test"), "_")
	if last := parts[len(parts)-1]; len(parts) > 1 && (slices.Contains(knownOS, last) || slices.Contains(knownArch, last)) {
		return true
	}
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, c := range group.List {
			if constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text) {
				return true
			}
		}
	}
	return false
}

// receiver is the name of a method's receiver type, or empty.
func receiver(decl *ast.FuncDecl) string {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return ""
	}
	expr := decl.Recv.List[0].Type
	for {
		switch t := expr.(type) {
		case *ast.StarExpr:
			expr = t.X
		case *ast.ParenExpr:
			expr = t.X
		case *ast.IndexExpr:
			expr = t.X
		case *ast.IndexListExpr:
			expr = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

// packageNames is what a directory declares: the package-level names and, for
// each selector name, the types that have it.
func packageNames(files []goFile) (decls map[string]bool, owners map[string]map[string]bool) {
	decls, owners = map[string]bool{}, map[string]map[string]bool{}
	own := func(member, typ string) {
		if owners[member] == nil {
			owners[member] = map[string]bool{}
		}
		owners[member][typ] = true
	}
	for _, f := range files {
		for _, decl := range f.file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					decls[d.Name.Name] = true
				} else {
					own(d.Name.Name, receiver(d))
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.ValueSpec:
						for _, n := range s.Names {
							decls[n.Name] = true
						}
					case *ast.TypeSpec:
						decls[s.Name.Name] = true
						var fields *ast.FieldList
						switch t := s.Type.(type) {
						case *ast.StructType:
							fields = t.Fields
						case *ast.InterfaceType:
							fields = t.Methods
						default:
							continue
						}
						for _, field := range fields.List {
							for _, n := range field.Names {
								own(n.Name, s.Name.Name)
							}
						}
					}
				}
			}
		}
	}
	return decls, owners
}

// testUses is the names the tests of a directory use: functions by name and
// methods by selector name. unplaced holds the names an external test takes
// from an import when the package's own path is not known.
type testUses struct {
	funcs, members map[string]map[string]bool
	unplaced       map[string]bool
}

func use(set map[string]map[string]bool, name, test string) {
	if set[name] == nil {
		set[name] = map[string]bool{}
	}
	set[name][test] = true
}

// importSpecs maps the local name of each import of a file to its path. An
// unaliased import takes the name its path suggests.
func importSpecs(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range file.Imports {
		target, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if spec.Name != nil {
			names[spec.Name.Name] = target
		} else {
			names[guessName(target)] = target
		}
	}
	return names
}

// guessName is the package name an import path suggests: its last element
// without a major version, a gopkg.in suffix or a go affix.
func guessName(target string) string {
	parts := strings.Split(target, "/")
	last := parts[len(parts)-1]
	if len(parts) > 1 && isVersion(last) {
		last = parts[len(parts)-2]
	}
	if i := strings.LastIndex(last, "."); i > 0 && isVersion(last[i+1:]) {
		last = last[:i]
	}
	last = strings.TrimSuffix(strings.TrimPrefix(last, "go-"), "-go")
	return last[strings.LastIndexAny(last, "-.")+1:]
}

func isVersion(s string) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(s, "v"))
	return strings.HasPrefix(s, "v") && err == nil && n > 0
}

// isTest reports a func TestXxx(t *testing.T). TestMain takes *testing.M, so
// it is not one.
func isTest(decl *ast.FuncDecl, imports map[string]string) bool {
	rest, ok := strings.CutPrefix(decl.Name.Name, "Test")
	first, _ := utf8.DecodeRuneInString(rest)
	params := decl.Type.Params.List
	if !ok || rest != "" && unicode.IsLower(first) || decl.Recv != nil || decl.Body == nil ||
		len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	switch t := star.X.(type) {
	case *ast.SelectorExpr:
		x, ok := t.X.(*ast.Ident)
		return ok && t.Sel.Name == "T" && imports[x.Name] == "testing"
	case *ast.Ident:
		return t.Name == "T" && imports["."] == "testing"
	}
	return false
}

func readUses(files []goFile, pkg, self string) testUses {
	uses := testUses{
		funcs: map[string]map[string]bool{}, members: map[string]map[string]bool{},
		unplaced: map[string]bool{},
	}
	for _, f := range files {
		if !f.test || f.constrained {
			continue
		}
		imports := importSpecs(f.file)
		external := f.file.Name.Name == pkg+"_test"
		if !external && f.file.Name.Name != pkg {
			continue
		}
		// The names that stand for the package under test.
		selves := map[string]bool{}
		for _, spec := range f.file.Imports {
			if target, err := strconv.Unquote(spec.Path.Value); err != nil || self == "" || target != self {
				continue
			}
			if spec.Name != nil {
				selves[spec.Name.Name] = true
			} else {
				selves[pkg] = true
			}
		}
		bare := !external || selves["."]
		lost := external && self == ""
		dotted := lost && imports["."] != "" && imports["."] != "testing"
		for _, decl := range f.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isTest(fn, imports) {
				continue
			}
			test := fn.Name.Name
			var visit func(ast.Node) bool
			visit = func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.SelectorExpr:
					if x, ok := n.X.(*ast.Ident); ok && x.Obj == nil {
						if selves[x.Name] {
							use(uses.funcs, n.Sel.Name, test)
							return false
						}
						if target, imported := imports[x.Name]; imported {
							if lost && target != "testing" {
								uses.unplaced[n.Sel.Name] = true
							}
							return false
						}
					}
					use(uses.members, n.Sel.Name, test)
					ast.Inspect(n.X, visit)
					return false
				case *ast.KeyValueExpr:
					if _, ok := n.Key.(*ast.Ident); ok {
						ast.Inspect(n.Value, visit)
						return false
					}
				case *ast.Field:
					ast.Inspect(n.Type, visit)
					return false
				case *ast.Ident:
					// An object means the file declares the name, so it is not the package's.
					if bare && n.Obj == nil {
						use(uses.funcs, n.Name, test)
					}
					if dotted && n.Obj == nil {
						uses.unplaced[n.Name] = true
					}
				}
				return true
			}
			ast.Inspect(fn.Body, visit)
		}
	}
	return uses
}

// qualifiers lists the identifiers of a file that select from something the
// file does not declare: imports, and variables of other files.
func qualifiers(file *ast.File) []*ast.Ident {
	var out []*ast.Ident
	ast.Inspect(file, func(node ast.Node) bool {
		if sel, ok := node.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Obj == nil {
				out = append(out, x)
			}
		}
		return true
	})
	return out
}

// onlyImports returns the imports of file that only body uses. ok is false
// when body uses a name that could be an import whose name the path does not
// give.
func onlyImports(fset *token.FileSet, file *ast.File, quals []*ast.Ident, decls map[string]bool, body *ast.BlockStmt) (only []TaskImport, ok bool) {
	only = []TaskImport{}
	inside, outside := map[string]bool{}, map[string]bool{}
	for _, x := range quals {
		if x.Pos() >= body.Pos() && x.End() <= body.End() {
			inside[x.Name] = true
		} else {
			outside[x.Name] = true
		}
	}
	known, unmatched := map[string]bool{}, false
	for _, decl := range file.Decls {
		gen, isGen := decl.(*ast.GenDecl)
		if !isGen || gen.Tok != token.IMPORT {
			continue
		}
		for _, spec := range gen.Specs {
			s := spec.(*ast.ImportSpec)
			target, err := strconv.Unquote(s.Path.Value)
			if err != nil {
				continue
			}
			name := guessName(target)
			if s.Name != nil {
				name = s.Name.Name
			}
			// A dot import gives no name to look for, so whether the masked file still uses it is not known.
			if name == "." {
				return nil, false
			}
			if name == "_" {
				continue
			}
			known[name] = true
			if s.Name == nil && !inside[name] && !outside[name] && target != "C" {
				unmatched = true
			}
			if !inside[name] || outside[name] {
				continue
			}
			var node ast.Node = s
			if len(gen.Specs) == 1 {
				node = gen
			}
			only = append(only, TaskImport{Path: target, Span: span(fset, node)})
		}
	}
	if unmatched {
		for name := range inside {
			if !known[name] && !outside[name] && !decls[name] && name != "error" {
				return nil, false
			}
		}
	}
	return only, true
}

func span(fset *token.FileSet, node ast.Node) Span {
	return Span{Start: fset.PositionFor(node.Pos(), false).Offset, End: fset.PositionFor(node.End(), false).Offset}
}

func listDir(fset *token.FileSet, dir *goDir, self string, out *MaskTasks) {
	slices.SortFunc(dir.files, func(a, b goFile) int { return strings.Compare(a.path, b.path) })
	pkg, cgo := "", false
	for _, f := range dir.files {
		if !f.test && !f.constrained && pkg == "" {
			pkg = f.file.Name.Name
		}
		for _, spec := range f.file.Imports {
			cgo = cgo || spec.Path.Value == `"C"`
		}
	}
	// Where every file is constrained, the tests still belong to the package.
	// A main package file beside another package is a build-ignored program, so it is tried last.
	for _, f := range dir.files {
		if !f.test && pkg == "" && f.file.Name.Name != "main" {
			pkg = f.file.Name.Name
		}
	}
	for _, f := range dir.files {
		if !f.test && pkg == "" {
			pkg = f.file.Name.Name
		}
	}
	decls, owners := packageNames(dir.files)
	uses := readUses(dir.files, pkg, self)
	// The tests of build-constrained files run in some builds only. They make no task, and they are why a function
	// only they call is left out rather than untested.
	var gated []goFile
	for _, f := range dir.files {
		if f.test && f.constrained {
			f.constrained = false
			gated = append(gated, f)
		}
	}
	hidden := readUses(gated, pkg, self)
	for _, f := range dir.files {
		if f.test {
			continue
		}
		generated := ast.IsGenerated(f.file)
		var quals []*ast.Ident
		for _, decl := range f.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name == "_" || fn.Recv == nil && fn.Name.Name == "init" {
				continue
			}
			name, typ := fn.Name.Name, receiver(fn)
			tests, gatedTests := uses.funcs[name], hidden.funcs[name]
			if fn.Recv != nil {
				name, tests, gatedTests = typ+"."+name, uses.members[fn.Name.Name], hidden.members[fn.Name.Name]
			}
			at := fset.PositionFor(fn.Pos(), false).Line
			leave := func(reason string) {
				out.LeftOut = append(out.LeftOut, LeftOut{Path: f.path, Line: at, Name: name, Reason: reason})
			}
			switch {
			case cgo:
				leave(leftCgo)
			case generated:
				leave(leftGenerated)
			case fn.Body == nil:
				leave(leftNoBody)
			case fn.Recv == nil && uses.unplaced[name]:
				leave(leftImportPath)
			case len(tests) == 0 && len(gatedTests) != 0:
				leave(leftConstrained)
			case len(tests) == 0:
			case f.constrained:
				leave(leftConstrained)
			case dir.unread:
				leave(leftUnread)
			case fn.Recv != nil && len(owners[fn.Name.Name]) != 1:
				leave(leftAmbiguous)
			default:
				if quals == nil {
					quals = qualifiers(f.file)
				}
				imports, ok := onlyImports(fset, f.file, quals, decls, fn.Body)
				if !ok {
					leave(leftImportName)
					continue
				}
				task := MaskTask{Path: f.path, Line: at, Name: name, Body: span(fset, fn.Body), Imports: imports}
				for test := range tests {
					task.Tests = append(task.Tests, test)
				}
				slices.Sort(task.Tests)
				out.Tasks = append(out.Tasks, task)
			}
		}
	}
}
