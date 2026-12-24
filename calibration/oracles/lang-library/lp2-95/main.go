// Command lp2-95 compares the Go import reader, with and without go.work, to
// go list. It prints counts and positions only.
//
// Usage: go run ./calibration/oracles/lang-library/lp2-95 <checkout> <out.json>
//
// Sample rule: every .go file under the modules go.work uses, sorted by path,
// every k-th one so that at most sampleSize are read.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"golang.org/x/mod/modfile"
)

const sampleSize = 400

type listed struct {
	ImportPath, Dir string
	Standard        bool
	ImportMap       map[string]string
	Imports         []string
	TestImports     []string
	XTestImports    []string
	Module          *struct {
		Path, Version string
		Main          bool
		Replace       *struct{ Path string }
	}
}

type target struct{ to, version string }

type view struct {
	imports  map[string]map[string]bool // package directory -> raw imports listed
	remap    map[string]map[string]string
	packages map[string]listed
}

type hidden struct{ fs.FS }

func (h hidden) Open(name string) (fs.File, error) {
	if b := path.Base(name); b == "go.work" || b == "go.work.sum" {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return h.FS.Open(name)
}

func (h hidden) ReadLink(name string) (string, error) { return fs.ReadLink(h.FS, name) }

func (h hidden) Lstat(name string) (fs.FileInfo, error) {
	if _, err := h.Stat(name); err != nil {
		return nil, err
	}
	return fs.Lstat(h.FS, name)
}

func (h hidden) Stat(name string) (fs.FileInfo, error) {
	if b := path.Base(name); b == "go.work" || b == "go.work.sum" {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return fs.Stat(h.FS, name)
}

type counts struct {
	Right, Wrong, Unverified, Unpinned, Unknown int
}

type result struct {
	Files, SampledFiles, Imports, NoOracle int
	With, Without                          counts
	Regressions, WrongWith, WrongWithout   []string
	Unverified                             []string
}

func main() {
	root, err := filepath.Abs(os.Args[1])
	check(err)
	root, err = filepath.EvalSymlinks(root)
	check(err)
	if _, err := os.Stat(os.Args[2]); err == nil {
		return // already measured
	}
	src, err := os.ReadFile(filepath.Join(root, "go.work"))
	check(err)
	work, err := modfile.ParseWork("go.work", src, nil)
	check(err)
	var modules []string
	for _, use := range work.Use {
		modules = append(modules, path.Clean(use.Path))
	}
	slices.Sort(modules)

	var files []string
	check(fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, ".go") || strings.Contains(name, "testdata/") {
			return err
		}
		if owner(root, modules, path.Dir(name)) != "" {
			files = append(files, name)
		}
		return nil
	}))
	slices.Sort(files)
	res := result{Files: len(files)}
	step := (len(files) + sampleSize - 1) / sampleSize

	on, off := map[string]view{}, map[string]view{}
	for _, m := range modules {
		on[m] = list(filepath.Join(root, m), filepath.Join(root, "go.work"))
		off[m] = list(filepath.Join(root, m), "off")
	}
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	check(err)
	for i := 0; i < len(files); i += step {
		name := files[i]
		body, err := os.ReadFile(filepath.Join(root, name))
		check(err)
		parsed, err := parser.ParseFile(token.NewFileSet(), name, body, parser.ImportsOnly)
		if err != nil {
			continue
		}
		res.SampledFiles++
		m := owner(root, modules, path.Dir(name))
		input := deps.Input{Path: name, Dialect: "go"}
		with, err := reader.ReadFile(context.Background(), os.DirFS(root), input, body)
		check(err)
		without, err := reader.ReadFile(context.Background(), hidden{os.DirFS(root)}, input, body)
		check(err)
		for _, spec := range parsed.Imports {
			raw, err := strconv.Unquote(spec.Path.Value)
			check(err)
			if raw == "C" {
				continue
			}
			res.Imports++
			at := name + ":" + raw
			goOn, okOn := resolve(root, on[m], path.Dir(name), raw)
			goOff, okOff := resolve(root, off[m], path.Dir(name), raw)
			if !okOn {
				res.NoOracle++
			}
			w := grade(&res.With, with, raw, goOn, okOn)
			wo := grade(&res.Without, without, raw, goOff, okOff)
			if w == "wrong" {
				res.WrongWith = append(res.WrongWith, at)
			}
			if w == "unverified" {
				res.Unverified = append(res.Unverified, at)
			}
			if wo == "wrong" {
				res.WrongWithout = append(res.WrongWithout, at)
			}
			if wo == "right" && (w == "unknown" || w == "unpinned") && okOn && goOn == goOff {
				res.Regressions = append(res.Regressions, at)
			}
		}
	}
	out, err := json.MarshalIndent(res, "", " ")
	check(err)
	check(os.WriteFile(os.Args[2], append(out, '\n'), 0o644))
}

// grade counts a definite edge as right only when go list gives the same target.
func grade(c *counts, got deps.FileDeps, raw string, want target, known bool) string {
	i := slices.IndexFunc(got.Edges, func(e deps.Edge) bool { return e.Kind == deps.KindImport && e.Raw == raw })
	if slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Raw == raw }) || i < 0 {
		if i >= 0 {
			c.Unpinned++
			return "unpinned"
		}
		c.Unknown++
		return "unknown"
	}
	if !known {
		c.Unverified++
		return "unverified"
	}
	if got.Edges[i].To == want.to && got.Edges[i].Version == want.version {
		c.Right++
		return "right"
	}
	c.Wrong++
	return "wrong"
}

// owner returns the used module that holds dir, stopping at a nested module.
func owner(root string, modules []string, dir string) string {
	for at := dir; ; at = path.Dir(at) {
		if _, err := os.Stat(filepath.Join(root, at, "go.mod")); err == nil {
			if slices.Contains(modules, at) {
				return at
			}
			return ""
		}
		if at == "." {
			return ""
		}
	}
}

func list(dir, gowork string) view {
	cmd := exec.Command("go", "list", "-e", "-deps", "-test", "-json", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK="+gowork, "GOFLAGS=")
	cmd.Stderr = io.Discard
	out, err := cmd.Output()
	check(err)
	v := view{imports: map[string]map[string]bool{}, remap: map[string]map[string]string{}, packages: map[string]listed{}}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p listed
		if err := dec.Decode(&p); err == io.EOF {
			return v
		} else {
			check(err)
		}
		if strings.Contains(p.ImportPath, " [") || strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		v.packages[p.ImportPath] = p
		if v.imports[p.Dir] == nil {
			v.imports[p.Dir], v.remap[p.Dir] = map[string]bool{}, map[string]string{}
		}
		for _, raw := range slices.Concat(p.Imports, p.TestImports, p.XTestImports) {
			v.imports[p.Dir][raw] = true
		}
		for from, to := range p.ImportMap {
			v.remap[p.Dir][from] = to
		}
	}
}

// resolve reports the target go list gives raw for a package in dir.
func resolve(root string, v view, dir, raw string) (target, bool) {
	at := filepath.Join(root, dir)
	name := raw
	if mapped := v.remap[at][raw]; mapped != "" {
		name, _, _ = strings.Cut(mapped, " ")
	}
	p, ok := v.packages[name]
	switch {
	case !ok || v.imports[at] == nil:
		return target{}, false
	case p.Standard:
		return target{to: "go:" + raw}, true
	case p.Module == nil || p.Module.Replace != nil && !p.Module.Main:
		return target{}, false
	case p.Module.Main:
		rel, err := filepath.Rel(root, p.Dir)
		return target{to: filepath.ToSlash(rel)}, err == nil
	}
	return target{to: "go:" + p.Module.Path + "+" + raw, version: p.Module.Version}, true
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
