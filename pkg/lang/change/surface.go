package change

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// SemverCandidate is what the exported surface of a changed Go package says
// about its next version. It is read from declaration text, so it is a
// candidate and never a verdict. Provisional.
const SemverCandidate HazardClass = "semver-candidate"

// The answers of a SurfaceChange.
const (
	SurfaceMajor      = "major"
	SurfaceMinor      = "minor"
	SurfaceUnknown    = "unknown"
	SurfaceNone       = "none"
	SurfaceOutOfScope = "out-of-scope"
)

const (
	surfaceCommand      = "command"
	surfaceInternal     = "internal"
	surfaceUnread       = "file-not-read"
	surfaceClause       = "package-clause"
	surfaceConstrained  = "build-constrained"
	surfaceChanged      = "exported-declaration-changed"
	surfaceMember       = "exported-member-removed"
	surfaceReferenced   = "referenced-declaration-changed"
	surfaceEmbedded     = "embedded-type"
	surfaceDependencies = "dependency-changed"
	surfaceImport       = "import-unresolved"
)

// SurfaceName is one declaration of a SurfaceChange. A method reads T.M.
// Provisional.
type SurfaceName struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Line int    `json:"line"`
}

// SurfaceChange is one changed Go package. Removed positions are on the old
// side, added and changed ones on the new side. Reasons says why the answer
// is unknown or out of scope. Provisional.
type SurfaceChange struct {
	Class   HazardClass   `json:"class"`
	Path    string        `json:"path"`
	Package string        `json:"package"`
	Answer  string        `json:"answer"`
	Reasons []string      `json:"reasons"`
	Removed []SurfaceName `json:"removed"`
	Added   []SurfaceName `json:"added"`
	Changed []SurfaceName `json:"changed"`
}

// surfaceDecl is one written declaration of a package-level name or a method.
type surfaceDecl struct {
	at          SurfaceName
	identity    string
	receiver    string // of a method
	public      bool
	constrained bool
	refs        []string     // identifiers its surface names
	carried     []surfaceUse // imported names whose types or values it takes over
	qualifiers  []string     // selected from, and no import of the file is named so
}

// surfaceUse is one name selected from an imported package.
type surfaceUse struct{ path, name string }

// surfacePackage is one side of one directory.
type surfacePackage struct {
	name     string
	files    int
	decls    map[string][]surfaceDecl
	embeds   map[string]bool // types that are embedded or embed
	problems []string
}

// ReadSurface reads a SurfaceChange for each directory whose Go files differ
// between the trees. It reads every non-test Go file of such a directory on
// both sides. Commands and internal packages are named out of scope.
// Provisional.
func ReadSurface(ctx context.Context, reader *lang.Reader, oldTree, newTree fs.FS, in view.ReviewInput) []SurfaceChange {
	dirs := map[string]bool{}
	add := func(name string) {
		if surfaceFile(path.Base(name)) && !slices.ContainsFunc(strings.Split(path.Dir(name), "/"), skippedDir) {
			dirs[path.Dir(name)] = true
		}
	}
	for _, f := range in.Files {
		add(f.Path)
	}
	for _, m := range in.Moved {
		add(m.From)
		add(m.To)
	}
	read := map[string][2]*surfacePackage{}
	load := func(dir string) (before, after *surfacePackage) {
		got, ok := read[dir]
		if !ok {
			got = [2]*surfacePackage{readSurfacePackage(ctx, reader, oldTree, dir), readSurfacePackage(ctx, reader, newTree, dir)}
			read[dir] = got
		}
		return got[0], got[1]
	}
	moved := surfaceMoves(oldTree, newTree, slices.Sorted(maps.Keys(dirs)), load)
	out := []SurfaceChange{}
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		before, after := load(dir)
		if !in.Delta.Complete {
			after.problems = append(after.problems, reasonTreeIncomplete)
		}
		if before.files == 0 && after.files == 0 {
			continue
		}
		c := classifySurfaceChange(before, after, moved(dir))
		c.Class, c.Path = SemverCandidate, dir
		if slices.Contains(strings.Split(dir, "/"), surfaceInternal) {
			c.Answer, c.Reasons = SurfaceOutOfScope, []string{surfaceInternal}
		}
		out = append(out, c)
	}
	return out
}

var moduleLine = regexp.MustCompile(`(?m)^module[ \t]+"?([^ \t\r\n"]+)`)

// nearestModule is the go.mod that governs a directory and the import path it
// gives the directory, "" when that cannot be read.
func nearestModule(tree fs.FS, dir string) (src []byte, module, imported string) {
	rel := ""
	for d := dir; ; d = path.Dir(d) {
		src, err := fs.ReadFile(tree, path.Join(d, "go.mod"))
		if err == nil {
			if m := moduleLine.FindSubmatch(src); m != nil {
				return src, string(m[1]), path.Join(string(m[1]), rel)
			}
			return src, "", ""
		}
		if d == "." || !errors.Is(err, fs.ErrNotExist) {
			return nil, "", ""
		}
		rel = path.Join(path.Base(d), rel)
	}
}

// requirement is the go.mod lines of the module that provides an import path,
// the longest module path that holds it.
func requirement(mod []byte, imported string) string {
	best, lines := "", []string{}
	for line := range strings.Lines(string(mod)) {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		if len(fields) > 0 && (fields[0] == "require" || fields[0] == "replace") {
			fields = fields[1:]
		}
		if len(fields) < 2 || imported != fields[0] && !strings.HasPrefix(imported, fields[0]+"/") || len(fields[0]) < len(best) {
			continue
		}
		if len(fields[0]) > len(best) {
			best, lines = fields[0], nil
		}
		lines = append(lines, strings.Join(fields, " "))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

// surfaceMoves reports, for an importing directory, whether a name it takes
// from an import may differ between the sides.
func surfaceMoves(oldTree, newTree fs.FS, dirs []string, load func(string) (*surfacePackage, *surfacePackage)) func(string) func(surfaceUse) bool {
	changed, unresolved := map[string]string{}, false // import path to directory
	for _, dir := range dirs {
		_, _, was := nearestModule(oldTree, dir)
		_, _, now := nearestModule(newTree, dir)
		changed[was], changed[now] = dir, dir
		// A directory only one side has may have no module on the other.
		unresolved = unresolved || was == "" && now == ""
	}
	var movedFrom func(dir string, seen map[[2]string]bool) func(surfaceUse) bool
	// same reports whether a name of a changed directory, its methods and all
	// that they name and take over read equal on both sides.
	var same func(dir, name string, seen map[[2]string]bool) bool
	same = func(dir, name string, seen map[[2]string]bool) bool {
		if seen[[2]string{dir, name}] {
			return true
		}
		seen[[2]string{dir, name}] = true
		before, after := load(dir)
		if len(before.problems) != 0 || len(after.problems) != 0 || before.name != after.name || len(before.decls[name]) == 0 {
			return false
		}
		keys := map[string]bool{name: true}
		for _, side := range []*surfacePackage{before, after} {
			for key, decls := range side.decls {
				if decls[0].receiver == name {
					keys[key] = true
				}
			}
		}
		moved := movedFrom(dir, seen)
		for key := range keys {
			if !slices.Equal(identities(before.decls[key]), identities(after.decls[key])) {
				return false
			}
			for _, d := range before.decls[key] {
				if slices.ContainsFunc(d.qualifiers, func(q string) bool { return len(before.decls[q]) == 0 }) ||
					slices.ContainsFunc(d.carried, moved) {
					return false
				}
				for _, ref := range d.refs {
					if len(before.decls[ref]) != 0 && !same(dir, ref, seen) {
						return false
					}
				}
			}
		}
		return true
	}
	movedFrom = func(dir string, seen map[[2]string]bool) func(surfaceUse) bool {
		oldMod, module, _ := nearestModule(oldTree, dir)
		newMod, _, _ := nearestModule(newTree, dir)
		return func(use surfaceUse) bool {
			if target, ok := changed[use.path]; ok {
				return !same(target, use.name, seen)
			}
			inside := module != "" && (use.path == module || strings.HasPrefix(use.path, module+"/"))
			// A standard library path has no dot in its first element.
			first, _, _ := strings.Cut(use.path, "/")
			if inside || !strings.Contains(first, ".") {
				return false
			}
			if unresolved {
				return true
			}
			was, now := requirement(oldMod, use.path), requirement(newMod, use.path)
			// No line names a provider, so any go.mod change may move it.
			if was == "" || now == "" {
				return !bytes.Equal(oldMod, newMod)
			}
			// A local replacement can change while its line stays.
			return was != now || strings.Contains(now, "=> .")
		}
	}
	return func(dir string) func(surfaceUse) bool {
		return func(use surfaceUse) bool { return movedFrom(dir, map[[2]string]bool{})(use) }
	}
}

func surfaceFile(base string) bool {
	return strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, "_test.go") &&
		!strings.HasPrefix(base, "_") && !strings.HasPrefix(base, ".")
}

// skippedDir is a directory the go command does not build.
func skippedDir(name string) bool {
	return name == "testdata" || name == "vendor" || strings.HasPrefix(name, "_") || (len(name) > 1 && name[0] == '.')
}

// classifySurfaceChange answers for one package. moved reports whether an
// imported name may differ between the sides.
func classifySurfaceChange(before, after *surfacePackage, moved func(surfaceUse) bool) SurfaceChange {
	out := SurfaceChange{Package: cmp.Or(after.name, before.name), Reasons: []string{},
		Removed: []SurfaceName{}, Added: []SurfaceName{}, Changed: []SurfaceName{}}
	if out.Package == "main" {
		out.Answer, out.Reasons = SurfaceOutOfScope, []string{surfaceCommand}
		return out
	}
	reasons := map[string]bool{}
	for _, side := range []*surfacePackage{before, after} {
		for _, p := range side.problems {
			reasons[p] = true
		}
	}
	unread := len(reasons) != 0
	if before.name != "" && after.name != "" && before.name != after.name {
		reasons[surfaceClause] = true
	}
	exposed := before.exposed()
	maps.Copy(exposed, after.exposed())
	embeds := func(receiver string) bool { return before.embeds[receiver] || after.embeds[receiver] }
	major := false
	for _, key := range slices.Sorted(maps.Keys(before.decls)) {
		old, now := before.decls[key], after.decls[key]
		top := old[0].receiver == ""
		public := old[0].public && (top || exposed[old[0].receiver])
		same := slices.Equal(identities(old), identities(now))
		switch {
		case public && len(now) == 0 && top:
			for _, d := range old {
				out.Removed = append(out.Removed, d.at)
			}
			if slices.ContainsFunc(old, func(d surfaceDecl) bool { return !d.constrained }) {
				major = true
			} else {
				reasons[surfaceConstrained] = true
			}
		case public && len(now) == 0:
			out.Removed = append(out.Removed, old[0].at)
			reasons[surfaceMember] = true
		case public && !same:
			out.Changed = append(out.Changed, now[0].at)
			reasons[surfaceChanged] = true
		case !same && exposed[key]:
			reasons[surfaceReferenced] = true
		}
		if public || exposed[key] {
			for _, d := range old {
				if slices.ContainsFunc(d.carried, moved) {
					reasons[surfaceDependencies] = true
				}
				// Neither an import nor a name of the package: the import
				// name guessed from a path was wrong.
				if slices.ContainsFunc(d.qualifiers, func(q string) bool { return len(before.decls[q]) == 0 }) {
					reasons[surfaceImport] = true
				}
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(after.decls)) {
		now := after.decls[key]
		if len(before.decls[key]) != 0 || !now[0].public || now[0].receiver != "" && !exposed[now[0].receiver] {
			continue
		}
		out.Added = append(out.Added, now[0].at)
		if now[0].receiver != "" && embeds(now[0].receiver) {
			reasons[surfaceEmbedded] = true
		}
	}
	// A removal needs both sides read whole.
	switch {
	case major && !unread:
		out.Answer = SurfaceMajor
		return out
	case len(reasons) != 0:
		out.Answer, out.Reasons = SurfaceUnknown, slices.Sorted(maps.Keys(reasons))
	case len(out.Added) != 0:
		out.Answer = SurfaceMinor
	default:
		out.Answer = SurfaceNone
	}
	return out
}

func identities(decls []surfaceDecl) []string {
	out := make([]string, len(decls))
	for i, d := range decls {
		out[i] = d.identity
	}
	slices.Sort(out)
	return out
}

// exposed is the names an importer can reach: the exported ones, what their
// declarations name, and the methods of those types.
func (p *surfacePackage) exposed() map[string]bool {
	methods := map[string][]string{}
	var queue []string
	for key, decls := range p.decls {
		if r := decls[0].receiver; r != "" {
			if decls[0].public {
				methods[r] = append(methods[r], key)
			}
		} else if decls[0].public {
			queue = append(queue, key)
		}
	}
	seen := map[string]bool{}
	for len(queue) > 0 {
		key := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if seen[key] || len(p.decls[key]) == 0 {
			continue
		}
		seen[key] = true
		queue = append(queue, methods[key]...)
		for _, d := range p.decls[key] {
			queue = append(queue, d.refs...)
		}
	}
	return seen
}

func readSurfacePackage(ctx context.Context, reader *lang.Reader, tree fs.FS, dir string) *surfacePackage {
	p := &surfacePackage{decls: map[string][]surfaceDecl{}, embeds: map[string]bool{}}
	entries, err := fs.ReadDir(tree, dir)
	if err != nil {
		if _, statErr := fs.Stat(tree, dir); statErr == nil {
			p.problems = []string{surfaceUnread}
		}
		return p
	}
	for _, e := range entries {
		if e.IsDir() || !surfaceFile(e.Name()) {
			continue
		}
		name := path.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > int64(lang.DefaultMaxFileBytes) {
			p.files++
			p.problems = append(p.problems, surfaceUnread)
			continue
		}
		src, err := fs.ReadFile(tree, name)
		if err != nil || !p.readFile(ctx, reader, name, src) {
			p.files++
			p.problems = append(p.problems, surfaceUnread)
		}
	}
	return p
}

// readFile adds one file's declarations and reports whether it read them all.
func (p *surfacePackage) readFile(ctx context.Context, reader *lang.Reader, name string, src []byte) bool {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	build := fileConstraint(path.Base(name), file)
	if build == "ignore" {
		return true
	}
	result, err := reader.Extract(ctx, lang.File{Path: name, Src: src})
	if err != nil || result.Skipped != "" || result.Incomplete {
		return false
	}
	p.files++
	switch {
	case p.name == "":
		p.name = file.Name.Name
	case p.name != file.Name.Name:
		p.problems = append(p.problems, surfaceClause)
	}
	imports, guessed := map[string]string{}, map[string][]string{}
	for _, s := range file.Imports {
		imported, err := strconv.Unquote(s.Path.Value)
		if err != nil {
			return false
		}
		switch {
		case s.Name == nil:
			guessed[importName(imported)] = append(guessed[importName(imported)], imported)
		case s.Name.Name == ".":
			return false
		default:
			imports[s.Name.Name] = imported
		}
	}
	// A written name wins. A guess two paths share names neither.
	for local, paths := range guessed {
		if imports[local] == "" && len(paths) == 1 {
			imports[local] = paths[0]
		}
	}
	whole := true
	text := func(n ast.Node) string {
		return string(src[fset.PositionFor(n.Pos(), false).Offset:fset.PositionFor(n.End(), false).Offset])
	}
	add := func(key, receiver string, node, ident ast.Node, fallback string, surface []ast.Node, carried []ast.Node) {
		from, to := fset.PositionFor(node.Pos(), false).Line, fset.PositionFor(node.End(), false).Line
		i := slices.IndexFunc(result.Symbols, func(s lang.Symbol) bool {
			return s.Name == key && s.Line >= from && s.Line <= to && s.Kind != "GoField"
		})
		if i < 0 {
			whole = false
			return
		}
		s := result.Symbols[i]
		d := surfaceDecl{receiver: receiver, public: s.Visibility == lang.VisibilityPublic, constrained: build != "",
			at: SurfaceName{Name: key, Path: name, Line: fset.PositionFor(ident.Pos(), false).Line}}
		body := s.BodyFingerprint
		if s.Kind == "GoFunc" || s.Kind == "GoMethod" {
			body = ""
		}
		d.identity = strings.Join([]string{s.Kind, s.SignatureFingerprint, body, s.ContextFingerprint, build}, "|")
		if s.SignatureFingerprint == "" && body == "" {
			d.identity += "|" + fallback
		}
		var qualified []string
		for _, n := range surface {
			refs, uses, unmatched := surfaceRefs(n, imports)
			d.refs = append(d.refs, refs...)
			d.qualifiers = append(d.qualifiers, unmatched...)
			for _, use := range uses {
				qualified = append(qualified, use.path)
				if slices.Contains(strings.Split(use.path, "/"), surfaceInternal) {
					d.carried = append(d.carried, use)
				}
			}
		}
		// An import that points elsewhere changes a declaration whose text stays.
		slices.Sort(qualified)
		d.identity += "|" + strings.Join(slices.Compact(qualified), " ")
		for _, n := range carried {
			_, uses, _ := surfaceRefs(n, imports)
			d.carried = append(d.carried, uses...)
		}
		p.decls[key] = append(p.decls[key], d)
	}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			key, receiver := decl.Name.Name, ""
			if decl.Recv != nil && len(decl.Recv.List) == 1 {
				receiver = baseName(decl.Recv.List[0].Type)
				key = receiver + "." + key
			} else if key == "init" || key == "_" {
				continue
			}
			add(key, receiver, decl, decl.Name, "", []ast.Node{decl.Type}, nil)
		case *ast.GenDecl:
			var effective *ast.ValueSpec // the const spec a bare one repeats
			for index, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					surface := []ast.Node{spec.Type}
					if spec.TypeParams != nil {
						surface = append(surface, spec.TypeParams)
					}
					for _, e := range embedded(spec.Type) {
						p.embeds[spec.Name.Name], p.embeds[baseName(e)] = true, true
					}
					if spec.Name.Name != "_" {
						// An alias takes over its whole target, a defined type
						// what it holds by value. Constraints bind callers.
						carried := surface
						if !spec.Assign.IsValid() {
							carried = append(byValue(spec.Type), surface[1:]...)
						}
						add(spec.Name.Name, "", spec, spec.Name, "", surface, carried)
					}
				case *ast.ValueSpec:
					if decl.Tok != token.CONST || len(spec.Values) != 0 {
						effective = spec
					}
					var surface []ast.Node
					if effective != nil {
						if effective.Type != nil {
							surface = append(surface, effective.Type)
						}
						for _, v := range effective.Values {
							surface = append(surface, v)
						}
					}
					// A variable with a written type takes over that type and
					// not its value.
					carried := surface
					if decl.Tok == token.VAR && effective.Type != nil {
						carried = surface[:1]
					}
					fallback := strconv.Itoa(index) + " " + text(spec)
					if effective != nil && effective != spec {
						fallback += " " + text(effective)
					}
					for _, n := range spec.Names {
						if n.Name != "_" {
							add(n.Name, "", spec, n, fallback, surface, carried)
						}
					}
				}
			}
		}
	}
	return whole
}

// surfaceRefs is the identifiers a node names, the names it selects from
// imports and the selected names that no import explains.
func surfaceRefs(n ast.Node, imports map[string]string) (refs []string, uses []surfaceUse, unmatched []string) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			r, used, u := surfaceRefs(n.Type, imports)
			refs, uses, unmatched = append(refs, r...), append(uses, used...), append(unmatched, u...)
			return false
		case *ast.SelectorExpr:
			if x, ok := n.X.(*ast.Ident); ok {
				if imports[x.Name] != "" {
					uses = append(uses, surfaceUse{imports[x.Name], n.Sel.Name})
					return false
				}
				unmatched = append(unmatched, x.Name)
			}
		case *ast.Ident:
			refs = append(refs, n.Name)
		}
		return true
	})
	return refs, uses, unmatched
}

// embedded is the embedded types of a struct or an interface.
func embedded(expr ast.Expr) []ast.Expr {
	var fields *ast.FieldList
	switch t := expr.(type) {
	case *ast.StructType:
		fields = t.Fields
	case *ast.InterfaceType:
		fields = t.Methods
	default:
		return nil
	}
	var out []ast.Expr
	for _, f := range fields.List {
		if len(f.Names) == 0 {
			out = append(out, f.Type)
		}
	}
	return out
}

// byValue is the parts of a type whose own shape becomes part of it: what it
// is defined over, its array elements, struct fields and embedded types. A
// type behind a pointer, slice, map, channel or signature is only named.
func byValue(expr ast.Expr) []ast.Node {
	switch t := expr.(type) {
	case *ast.StarExpr, *ast.MapType, *ast.ChanType, *ast.FuncType:
		return nil
	case *ast.ParenExpr:
		return byValue(t.X)
	case *ast.ArrayType:
		if t.Len == nil {
			return nil
		}
		return byValue(t.Elt)
	case *ast.StructType:
		var out []ast.Node
		for _, f := range t.Fields.List {
			if len(f.Names) == 0 {
				out = append(out, f.Type)
			} else {
				out = append(out, byValue(f.Type)...)
			}
		}
		return out
	case *ast.InterfaceType:
		var out []ast.Node
		for _, e := range embedded(t) {
			out = append(out, e)
		}
		return out
	}
	return []ast.Node{expr}
}

// baseName is the type name under a pointer, type arguments or a package.
func baseName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return baseName(t.X)
	case *ast.ParenExpr:
		return baseName(t.X)
	case *ast.IndexExpr:
		return baseName(t.X)
	case *ast.IndexListExpr:
		return baseName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	}
	return ""
}

var majorSuffix = regexp.MustCompile(`^v[0-9]+$`)

// importName is the name an import path is used by when none is written.
func importName(imported string) string {
	base := path.Base(imported)
	if majorSuffix.MatchString(base) && path.Dir(imported) != "." {
		base = path.Base(path.Dir(imported))
	}
	base, _, _ = strings.Cut(base, ".")
	return base[strings.LastIndexByte(base, '-')+1:]
}

var (
	goosSuffix   = []string{"aix", "android", "darwin", "dragonfly", "freebsd", "illumos", "ios", "js", "linux", "netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows", "zos"}
	goarchSuffix = []string{"386", "amd64", "arm", "arm64", "loong64", "mips", "mips64", "mips64le", "mipsle", "ppc64", "ppc64le", "riscv64", "s390x", "wasm"}
)

// fileConstraint is what limits the builds a file is part of, "" for none.
func fileConstraint(base string, file *ast.File) string {
	var goBuild, plusBuild []string
	for _, group := range file.Comments {
		for _, c := range group.List {
			if c.Pos() >= file.Package {
				continue
			}
			expr, err := constraint.Parse(c.Text)
			switch {
			case err != nil:
			case constraint.IsGoBuild(c.Text):
				goBuild = append(goBuild, expr.String())
			case constraint.IsPlusBuild(c.Text):
				plusBuild = append(plusBuild, expr.String())
			}
		}
	}
	// The older constraint lines count only where no newer one replaces them.
	out := goBuild
	if len(out) == 0 {
		out = plusBuild
	}
	if slices.Contains(out, "ignore") {
		return "ignore"
	}
	parts := strings.Split(strings.TrimSuffix(base, ".go"), "_")
	if n := len(parts); n > 1 && slices.Contains(goarchSuffix, parts[n-1]) {
		out, parts = append(out, parts[n-1]), parts[:n-1]
	}
	if n := len(parts); n > 1 && slices.Contains(goosSuffix, parts[n-1]) {
		out = append(out, parts[n-1])
	}
	if slices.ContainsFunc(file.Imports, func(s *ast.ImportSpec) bool { return s.Path.Value == `"C"` }) {
		out = append(out, "cgo")
	}
	return strings.Join(out, " ")
}
