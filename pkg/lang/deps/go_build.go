package deps

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// GoBuildConfig names one admitted GOOS/GOARCH/cgo0 or cgo1 configuration.
type GoBuildConfig string

var goBuildConfigurations = strings.Fields(
	"darwin/amd64/cgo0 darwin/amd64/cgo1 darwin/arm64/cgo0 darwin/arm64/cgo1 " +
		"linux/amd64/cgo0 linux/amd64/cgo1 linux/arm64/cgo0 linux/arm64/cgo1 windows/amd64/cgo0 windows/amd64/cgo1",
)

// WithGoBuildConfig returns a view of one stable tree for forward Go dependency
// closure over imports and optional embeds. ReadFiles and GoDirectoryMembers
// use the same explicit configuration when given this view. Source bytes and
// all caller-supplied filesystem contents are preserved.
func WithGoBuildConfig(tree fs.FS, config GoBuildConfig) (fs.FS, error) {
	if !slices.Contains(goBuildConfigurations, string(config)) {
		return nil, fmt.Errorf("Go build configuration %q: choose from %s", config, strings.Join(goBuildConfigurations, ", "))
	}
	if tree == nil {
		return nil, fmt.Errorf("Go build configuration requires a tree")
	}
	parts := strings.Split(string(config), "/")
	return &goBuildView{
		FS:          tree,
		repo:        repositoryFS{view: tree},
		target:      goBuildTarget{os: parts[0], arch: parts[1], cgo: parts[2] == "cgo1"},
		files:       make(map[string]goBuildFile),
		directories: make(map[string]goBuildDirectory),
		entryReads:  make(map[string]goBuildEntries),
		parsedFiles: make(map[string]goBuildParse),
	}, nil
}

type goBuildTarget struct {
	os, arch string
	cgo      bool
}

func (t goBuildTarget) tag(name string) bool {
	switch name {
	case "gc":
		return true
	case "unix":
		return t.os == "darwin" || t.os == "linux"
	case "cgo":
		return t.cgo
	default:
		return name == t.os || name == t.arch
	}
}

func (t goBuildTarget) acceptsFileName(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	first := strings.IndexByte(stem, '_')
	if first < 0 {
		return true
	}
	parts := strings.Split(stem[first:], "_")
	if parts[len(parts)-1] == "test" {
		parts = parts[:len(parts)-1]
	}
	last := parts[len(parts)-1]
	if len(parts) >= 2 && slices.Contains(goTargetOS, parts[len(parts)-2]) && slices.Contains(goTargetArch, last) {
		return t.tag(parts[len(parts)-2]) && t.tag(last)
	}
	return !knownGoTarget(last) || t.tag(last)
}

type goBuildSelection uint8

const (
	goBuildUndecided goBuildSelection = iota
	goBuildOut
	goBuildIn
	goBuildCgoOnlyOut
)

type goBuildFile struct {
	selection     goBuildSelection
	packageName   string
	unconditional bool
	cgoDirective  bool
	refusal       UnknownCode
}

type goBuildDirectory struct {
	listed      bool
	packageName string
	in          []string
	canBind     bool
	canExpand   bool
}

type goBuildEntries struct {
	entries []fs.DirEntry
	code    UnknownCode
}

type goBuildParse struct {
	file *ast.File
	err  error
	code UnknownCode
}

type goBuildView struct {
	fs.FS
	repo        repositoryFS
	target      goBuildTarget
	mu          sync.Mutex
	files       map[string]goBuildFile
	directories map[string]goBuildDirectory
	entryReads  map[string]goBuildEntries
	parsedFiles map[string]goBuildParse
}

func (v *goBuildView) Lstat(name string) (fs.FileInfo, error) {
	return v.repo.Stat(name)
}

func (v *goBuildView) ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(v.FS, name)
}

func (v *goBuildView) entries(dir string) ([]fs.DirEntry, UnknownCode) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if cached, ok := v.entryReads[dir]; ok {
		return cached.entries, cached.code
	}
	entries, code := packageEntries(v.repo, dir)
	v.entryReads[dir] = goBuildEntries{entries, code}
	return entries, code
}

func (v *goBuildView) parsed(name string) (*ast.File, error, UnknownCode) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if cached, ok := v.parsedFiles[name]; ok {
		return cached.file, cached.err, cached.code
	}
	src, code := readSource(v.repo, name)
	var file *ast.File
	var err error
	if code == "" {
		file, err = parser.ParseFile(token.NewFileSet(), name, src, parser.ParseComments|parser.SkipObjectResolution)
	}
	v.parsedFiles[name] = goBuildParse{file, err, code}
	return file, err, code
}

func (v *goBuildView) file(ctx context.Context, name string) goBuildFile {
	v.mu.Lock()
	cached, ok := v.files[name]
	v.mu.Unlock()
	if ok {
		return cached
	}
	result := v.selectFile(ctx, name)
	if ctx.Err() == nil {
		v.mu.Lock()
		v.files[name] = result
		v.mu.Unlock()
	}
	return result
}

func (v *goBuildView) selectFile(ctx context.Context, name string) goBuildFile {
	base := path.Base(name)
	if !v.target.acceptsFileName(base) || strings.HasSuffix(base, "_test.go") ||
		strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
		return goBuildFile{selection: goBuildOut}
	}
	if !validTreePath(name) {
		return goBuildFile{refusal: UnknownUnsupportedConstruct}
	}
	src, code := readSource(v.repo, name)
	if code != "" {
		return goBuildFile{refusal: code}
	}
	header := configuredGoHeader(src)
	switch header.selection(ctx, v.target) {
	case goBuildOut:
		return goBuildFile{selection: goBuildOut}
	case goBuildUndecided:
		return goBuildFile{refusal: UnknownUnsupportedConstruct}
	}
	imports, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return goBuildFile{refusal: UnknownParseError}
	}
	selected := goBuildFile{selection: goBuildIn, packageName: imports.Name.Name}
	cgo := hasCgoImport(imports)
	if cgo && !v.target.cgo {
		selected.selection = goBuildCgoOnlyOut
		selected.cgoDirective = goBuildCgoDirective(imports)
		return selected
	}
	if !cgo && len(header.lines) == 0 && !goConditionalName(base) {
		file, err, code := v.parsed(name)
		selected.unconditional = code == "" && err == nil && !hasBuildConstraint(file)
	}
	return selected
}

// A cgo directive attached to the import can affect the package even when
// the ordinary Go file set is already known.
func goBuildCgoDirective(file *ast.File) bool {
	hasDirective := func(group *ast.CommentGroup) bool {
		for _, line := range strings.Split(group.Text(), "\n") {
			line = strings.TrimSpace(line)
			if line == "#cgo" || strings.HasPrefix(line, "#cgo ") || strings.HasPrefix(line, "#cgo\t") {
				return true
			}
		}
		return false
	}
	for _, decl := range file.Decls {
		imports, ok := decl.(*ast.GenDecl)
		if !ok || imports.Tok != token.IMPORT {
			continue
		}
		for _, spec := range imports.Specs {
			item := spec.(*ast.ImportSpec)
			raw, err := strconv.Unquote(item.Path.Value)
			if err == nil && raw == "C" && (hasDirective(item.Doc) || !imports.Lparen.IsValid() && hasDirective(imports.Doc)) {
				return true
			}
		}
	}
	return false
}

func (v *goBuildView) directory(ctx context.Context, dir string) goBuildDirectory {
	v.mu.Lock()
	result, ok := v.directories[dir]
	v.mu.Unlock()
	if ok {
		return result
	}
	result = v.selectDirectory(ctx, dir)
	if ctx.Err() == nil {
		v.mu.Lock()
		v.directories[dir] = result
		v.mu.Unlock()
	}
	return result
}

func (v *goBuildView) selectDirectory(ctx context.Context, dir string) goBuildDirectory {
	entries, code := v.entries(dir)
	if code != "" {
		return goBuildDirectory{}
	}
	result := goBuildDirectory{listed: true}
	var excludedCgo []goBuildFile
	var undecided, mixed, unconditional bool
	for _, entry := range entries {
		if ctx.Err() != nil {
			return goBuildDirectory{}
		}
		if !goDirectoryCandidate(entry) {
			continue
		}
		name := path.Join(dir, entry.Name())
		file := v.file(ctx, name)
		switch file.selection {
		case goBuildUndecided:
			undecided = true
		case goBuildCgoOnlyOut:
			excludedCgo = append(excludedCgo, file)
		case goBuildIn:
			result.in = append(result.in, name)
			if result.packageName == "" {
				result.packageName = file.packageName
			}
			mixed = mixed || result.packageName != file.packageName
			unconditional = unconditional || file.unconditional
		}
	}
	oneClause := result.packageName != "" && !mixed && result.packageName != "documentation"
	result.canBind = oneClause && result.packageName != "main" && unconditional
	badCgo := slices.ContainsFunc(excludedCgo, func(file goBuildFile) bool {
		return file.packageName != result.packageName || file.cgoDirective
	})
	result.canExpand = oneClause && !undecided && !badCgo
	return result
}

func goPackageEntries(repo repositoryFS, dir string) ([]fs.DirEntry, UnknownCode) {
	if view, ok := repo.view.(*goBuildView); ok {
		return view.entries(dir)
	}
	return repo.goPackages.entries(repo, dir)
}

func goPackageFile(repo repositoryFS, name string) (*ast.File, error, UnknownCode) {
	if view, ok := repo.view.(*goBuildView); ok {
		return view.parsed(name)
	}
	return repo.goPackages.parsed(repo, name)
}

func parseGoPackageFile(repo repositoryFS, name string) (*ast.File, error, UnknownCode) {
	src, code := readSource(repo, name)
	if code != "" {
		return nil, nil, code
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ParseComments|parser.SkipObjectResolution)
	return file, err, ""
}
