package deps

import (
	"bytes"
	"context"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/internal/langlink"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const cueModuleFile = "cue.mod/module.cue"

// cueModTrees are the directories under cue.mod a dependency is read from.
// CUE reads them as one.
var cueModTrees = [...]string{"gen", "pkg", "usr"}

var (
	cueBuildTag    = regexp.MustCompile(`(?m)^[ \t]*@if\(`)
	cueModuleLabel = regexp.MustCompile(`(?:^|[{,])[ \t]*"?module"?[ \t]*:[ \t]*`)
)

// cueReader is nil when the program did not link the CUE family.
var cueReader = sync.OnceValue(func() *lang.Reader {
	if _, ok := langlink.Lookup("cue"); !ok {
		return nil
	}
	r, err := lang.New(lang.Link("cue"))
	if err != nil {
		return nil
	}
	return r
})

// cueTree caches, for one read, what each CUE file declares.
type cueTree struct{ files map[string]cueFile }

// cueFile is what resolution needs of one file. A non-empty gap says why it is
// not all known.
type cueFile struct {
	pkg        string
	imports    []lang.Symbol
	moduleLine int
	tagged     bool
	gap        UnknownCode
}

func init() { admissions["cue"] = measured }

// CUEImports reads what one CUE file of repo imports: the files each import path reaches, and the paths that are
// not resolved. It is what cue.DiffSchemaPackages follows imports with. Provisional.
func CUEImports(ctx context.Context, repo fs.FS, name string, src []byte) (map[string][]string, []string) {
	r, err := New()
	if err != nil {
		return nil, nil
	}
	read, err := r.ReadFile(ctx, repo, Input{Path: name, Dialect: "cue"}, src)
	if err != nil {
		return nil, nil
	}
	targets := map[string][]string{}
	var unresolved []string
	for _, row := range Rows(read) {
		switch {
		case row.Kind == RowEdge && row.Edge.Kind == KindImport:
			targets[row.Edge.Raw] = append(targets[row.Edge.Raw], row.Edge.To)
		case row.Kind == RowUnknown && row.Unknown.Raw != "":
			unresolved = append(unresolved, row.Unknown.Raw)
		}
	}
	return targets, unresolved
}

// cueBody blanks the comment lines that open a file, keeping line numbers. The
// Reader skips a file marked generated, and a generated package is still built.
func cueBody(src []byte) []byte {
	lines := bytes.SplitAfter(src, []byte("\n"))
	var out []byte
	for i, line := range lines {
		text := bytes.TrimSpace(line)
		if len(text) > 0 && !bytes.HasPrefix(text, []byte("//")) {
			return append(out, bytes.Join(lines[i:], nil)...)
		}
		out = append(out, '\n')
	}
	return out
}

func parseCUEFile(ctx context.Context, name string, src []byte) cueFile {
	r := cueReader()
	if r == nil {
		return cueFile{gap: UnknownUnsupportedConstruct}
	}
	res, err := r.Extract(ctx, lang.File{Path: name, Src: cueBody(src)})
	if err != nil || res.Skipped != "" {
		return cueFile{gap: UnknownReadLimit}
	}
	f := cueFile{tagged: cueBuildTag.Match(src)}
	if res.Incomplete || res.SyntaxErrorCount > 0 {
		f.gap = UnknownParseError
	}
	for _, s := range res.Symbols {
		switch {
		case s.Kind == "CUEPackage":
			f.pkg = strings.TrimPrefix(s.Name, "package/")
		case s.Kind == "CUEImport":
			f.imports = append(f.imports, s)
		case s.Name == "module" && f.moduleLine == 0:
			f.moduleLine = s.Line
		}
	}
	return f
}

func (t *cueTree) file(ctx context.Context, repo repositoryFS, name string) cueFile {
	if f, ok := t.files[name]; ok {
		return f
	}
	src, code := readSource(repo, name)
	f := cueFile{gap: code}
	if code == "" {
		f = parseCUEFile(ctx, name, src)
	}
	if ctx.Err() == nil {
		if t.files == nil {
			t.files = map[string]cueFile{}
		}
		t.files[name] = f
	}
	return f
}

// cueDir reports whether dir is a directory spelled exactly so.
func cueDir(repo repositoryFS, dir string) bool {
	if dir == "." {
		return true
	}
	at := "."
	for _, part := range strings.Split(dir, "/") {
		if mode, ok := repo.godot.list(repo, at)[part]; !ok || !mode.IsDir() {
			return false
		}
		at = path.Join(at, part)
	}
	return true
}

// cuePackage is the files of package pkg that dir and each directory above it,
// up to stop, add to an import. A dir with none of its own adds nothing.
func cuePackage(ctx context.Context, repo repositoryFS, dir, stop, pkg string, gap func(UnknownCode)) []string {
	if !cueDir(repo, dir) {
		return nil
	}
	var out []string
	for first := true; ; first = false {
		n := len(out)
		entries := repo.godot.list(repo, dir)
		if len(entries) == 0 && !first {
			gap(UnknownMissingConfig)
		}
		for name, mode := range entries {
			if mode.IsDir() || path.Ext(name) != ".cue" || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") ||
				strings.HasSuffix(name, "_test.cue") || strings.HasSuffix(name, "_tool.cue") {
				continue
			}
			if !mode.IsRegular() {
				gap(UnknownUnsupportedConstruct)
				continue
			}
			target := path.Join(dir, name)
			f := repo.cue.file(ctx, repo, target)
			switch {
			case f.pkg == "" && f.gap != "":
				gap(f.gap)
			case f.pkg != pkg:
			case f.tagged:
				// Only a build with its tag reads the file.
				gap(UnknownUnsupportedConstruct)
			default:
				out = append(out, target)
			}
		}
		if first && len(out) == n || dir == stop || dir == "." {
			break
		}
		dir = path.Dir(dir)
	}
	slices.Sort(out)
	return out
}

func cueVendored(ctx context.Context, repo repositoryFS, root, importPath, pkg string, gap func(UnknownCode)) []string {
	var out []string
	for _, tree := range cueModTrees {
		base := path.Join(root, "cue.mod", tree)
		out = append(out, cuePackage(ctx, repo, path.Join(base, importPath), base, pkg, gap)...)
	}
	return out
}

// cueModuleRoot is the directory of the nearest module file. A file under
// cue.mod belongs to the module that holds that cue.mod.
func cueModuleRoot(repo repositoryFS, name string) (string, bool) {
	dir := path.Dir(name)
	if parts := strings.Split(dir, "/"); slices.Contains(parts, "cue.mod") {
		dir = path.Join(".", path.Join(parts[:slices.Index(parts, "cue.mod")]...))
	}
	for ; ; dir = path.Dir(dir) {
		if repo.godot.file(repo, path.Join(dir, cueModuleFile)) {
			return dir, true
		}
		if dir == "." {
			return "", false
		}
	}
}

// cueModulePath is the string written on the line of the module field, with
// its major version dropped. A module file may declare none.
func cueModulePath(repo repositoryFS, name string, line int) (string, bool) {
	if line == 0 {
		return "", true
	}
	src, code := readSource(repo, name)
	lines := bytes.Split(src, []byte("\n"))
	if code != "" || line > len(lines) {
		return "", false
	}
	// The label may be quoted, and other fields may share its line.
	text := string(lines[line-1])
	at := cueModuleLabel.FindStringIndex(text)
	if at == nil {
		return "", false
	}
	text = text[at[1]:]
	quoted, err := strconv.QuotedPrefix(text)
	if err != nil {
		return "", false
	}
	value, err := strconv.Unquote(quoted)
	value, _, _ = strings.Cut(value, "@")
	return value, err == nil && value != ""
}

func readCUEDependencies(ctx context.Context, repo repositoryFS, src []byte, resolver Resolver, out *result) {
	if strings.HasSuffix("/"+out.Path, "/"+cueModuleFile) {
		return
	}
	unknown := func(code UnknownCode, raw string, line int) {
		out.addUnknown(Unknown{Code: code, Raw: raw, Line: line, DecidableBy: []DecidableBy{DecideToolchain}})
	}
	gap := func(code UnknownCode) { unknown(code, "", 0) }
	self := parseCUEFile(ctx, out.Path, src)
	if self.gap != "" {
		gap(self.gap)
	}
	if bytes.Contains(src, []byte("@embed(")) {
		gap(UnknownUnsupportedConstruct)
	}
	if resolver != nil {
		for _, s := range self.imports {
			out.resolveExtension(ctx, resolver, ResolveRequest{Repo: repo, From: out.Path, Raw: s.Name, Kind: KindImport, Line: s.Line})
		}
		return
	}
	root, found := cueModuleRoot(repo, out.Path)
	if !found {
		gap(UnknownMissingConfig)
		return
	}
	edge := func(kind Kind, to, raw string, line int) {
		if to != out.Path {
			out.addEdge(Edge{Kind: kind, Raw: raw, To: to, Resolution: ResolvedFile, Line: line, Provenance: ProvenanceBuiltin})
		}
	}
	moduleFile := path.Join(root, cueModuleFile)
	edge(KindBuildInput, moduleFile, "", 0)
	module := repo.cue.file(ctx, repo, moduleFile)
	modulePath, ok := cueModulePath(repo, moduleFile, module.moduleLine)
	if module.gap != "" {
		gap(module.gap)
	} else if !ok {
		gap(UnknownMissingConfig)
	}

	if self.pkg != "" && self.pkg != "_" {
		var siblings []string
		vendored := false
		for _, tree := range cueModTrees {
			base := path.Join(root, "cue.mod", tree)
			if dir := path.Dir(out.Path); dir == base || strings.HasPrefix(dir, base+"/") {
				siblings = cueVendored(ctx, repo, root, strings.TrimPrefix(strings.TrimPrefix(dir, base), "/"), self.pkg, gap)
				vendored = true
			}
		}
		if !vendored {
			siblings = cuePackage(ctx, repo, path.Dir(out.Path), root, self.pkg, gap)
		}
		for _, to := range siblings {
			edge(KindBuildInput, to, "", 0)
		}
	}

	for _, s := range self.imports {
		if ctx.Err() != nil {
			return
		}
		bare, pkg, qualified := strings.Cut(s.Name, ":")
		bare, _, _ = strings.Cut(bare, "@")
		if !qualified {
			pkg = path.Base(bare)
		}
		rest, inside := strings.CutPrefix(bare, modulePath)
		inside = inside && modulePath != "" && (rest == "" || rest[0] == '/')
		first, _, _ := strings.Cut(bare, "/")
		if !inside && !strings.Contains(first, ".") {
			continue // the standard library
		}
		if !fs.ValidPath(bare) {
			unknown(UnknownUnsupportedConstruct, s.Name, s.Line)
			continue
		}
		var targets []string
		if inside {
			targets = cuePackage(ctx, repo, path.Join(root, rest), root, pkg, gap)
		}
		// Generated definitions of the module's own packages live under cue.mod.
		if len(targets) == 0 {
			targets = cueVendored(ctx, repo, root, bare, pkg, gap)
		}
		if len(targets) == 0 {
			code := UnknownExternalUnpinned
			if inside {
				code = UnknownMissingConfig
			}
			unknown(code, s.Name, s.Line)
		}
		for _, to := range targets {
			edge(KindImport, to, s.Name, s.Line)
		}
	}
}
