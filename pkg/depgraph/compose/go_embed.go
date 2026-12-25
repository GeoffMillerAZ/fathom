package compose

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// goEmbedding is what the go:embed directives say of a set of changed paths.
type goEmbedding struct {
	lib, tests map[string]bool // folders whose library, or only tests, embed one
	matched    map[string]bool // changed paths that some pattern matches
	built      map[string]bool // of those, the ones a file of the build matches
	stops      []GoPackageStop // files whose patterns could not be read
}

// goEmbedSeeds matches the go:embed patterns of the tree against the changed
// paths, so a deleted file matches too. A pattern is relative to its folder,
// so only the Go files of a folder above a changed path are read. The deps
// reader applies the patterns, to a tree that holds only one changed path and
// the go.mod files above it.
func goEmbedSeeds(ctx context.Context, repo *os.Root, changed []string, build *goBuild, limit int64) (goEmbedding, error) {
	out := goEmbedding{lib: map[string]bool{}, tests: map[string]bool{}, matched: map[string]bool{}, built: map[string]bool{}}
	below := map[string][]string{} // folder to the changed paths under it
	for _, p := range changed {
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			below[dir] = append(below[dir], p)
			if dir == "." {
				break
			}
		}
	}
	reader, err := deps.New()
	if err != nil {
		return out, err
	}
	exists := func(name string) bool {
		_, err := repo.Lstat(filepath.FromSlash(name))
		return err == nil
	}
	// A scan that ran out of time leaves the rest of the patterns unread.
	outOfTime := func() (goEmbedding, error) {
		out.stops = append(out.stops, newGoStop(goStopPath, ".", 0, ""))
		return out, nil
	}
	for dir, targets := range below {
		entries, err := fs.ReadDir(repo.FS(), dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			// A file named where a folder was is not a folder to read.
			if info, statErr := repo.Lstat(filepath.FromSlash(dir)); statErr != nil || info.IsDir() {
				out.stops = append(out.stops, newGoStop(goStopPath, dir, 0, ""))
			}
			continue
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return outOfTime()
			}
			name := path.Join(dir, entry.Name())
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || goIgnoredName(name) {
				continue
			}
			src, err := goReadFile(repo, name, limit)
			if err != nil || !entry.Type().IsRegular() {
				out.stops = append(out.stops, newGoStop(goStopFile, name, 0, ""))
				continue
			}
			directives, code := goEmbedDirectives(src)
			if code != "" {
				out.stops = append(out.stops, newGoStop(code, name, 0, ""))
			}
			if len(directives) == 0 {
				continue
			}
			// One var per directive puts directive i on line 3+2i.
			synthetic := "package p\nimport _ \"embed\"\n"
			for _, d := range directives {
				synthetic += d + "\nvar _ string\n"
			}
			inBuild, _ := build.has(name, src)
			// A pattern fails as a whole, so each path is matched alone.
			for _, p := range targets {
				tree := goMemFS{name: src, p: nil}
				for at := path.Dir(p); at != dir && at != "."; at = path.Dir(at) {
					if mod := path.Join(at, "go.mod"); exists(mod) {
						tree[mod] = nil
					}
				}
				read, err := reader.ReadFile(ctx, tree, deps.Input{Path: name, Dialect: "go"}, []byte(synthetic))
				if ctx.Err() != nil {
					return outOfTime()
				}
				if err != nil {
					return out, err
				}
				for _, u := range read.Unknowns {
					if u.Raw == "" && u.Line >= 3 {
						out.stops = append(out.stops, newGoStop(goStopEmbed, name, 0, ""))
					}
				}
				if !slices.ContainsFunc(read.Edges, func(e deps.Edge) bool { return e.Kind == deps.KindEmbed && e.To == p }) {
					continue
				}
				out.matched[p] = true
				if !inBuild {
					continue
				}
				out.built[p] = true
				if strings.HasSuffix(name, "_test.go") {
					out.tests[dir] = true
				} else {
					out.lib[dir] = true
				}
			}
		}
	}
	return out, nil
}

// goEmbedDirectives gives the go:embed comments of a file that imports embed.
// A code says they could not be read.
func goEmbedDirectives(src []byte) ([]string, string) {
	set := token.NewFileSet()
	head, err := parser.ParseFile(set, "", src, parser.ImportsOnly)
	if err != nil {
		return nil, goStopParse
	}
	if !slices.ContainsFunc(head.Imports, func(s *ast.ImportSpec) bool {
		name, err := strconv.Unquote(s.Path.Value)
		return err == nil && name == "embed"
	}) {
		return nil, ""
	}
	file, err := parser.ParseFile(set, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, goStopEmbed
	}
	var out []string
	for _, group := range file.Comments {
		for _, c := range group.List {
			if d, ok := ast.ParseDirective(c.Pos(), c.Text); ok && d.Tool == "go" && d.Name == "embed" {
				out = append(out, c.Text)
			}
		}
	}
	return out, ""
}

// GoEmbeddedPaths gives the paths, of those given, that a go:embed pattern of
// the tree matches. A path need not exist. Provisional.
func GoEmbeddedPaths(ctx context.Context, repo *os.Root, paths []string, limits Limits) ([]string, error) {
	found, err := goEmbedSeeds(ctx, repo, paths, nil, limits.Bytes)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, p := range paths {
		if found.matched[p] {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
