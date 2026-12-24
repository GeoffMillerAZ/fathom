//go:build ignore

// record runs the Go toolchain on a sample of the Go test mutants of pinned
// modules and writes what it saw.
//
//	go run record.go FATHOM_LANG RECORDS MODULE@VERSION...
//
// FATHOM_LANG is a built binary. The sample is, for each module, operator and
// place (inside a function literal or not), the first mutants in the order of a
// hash of their position. A case is appended to RECORDS.work as it finishes, so
// a second start goes on from there. RECORDS is one header line per module,
// then one array per mutant of it: file, operator, offset, whether inside a
// function literal, digest, vet and seen. It holds no file text.
package main

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	perPlace   = 40
	perClosure = 20
	workers    = 3
)

type header struct {
	Module, Version string
	// Listed counts the edits and the refusals, by operator and by reason,
	// over the test files the toolchain builds in packages whose tests pass.
	Listed   map[string]int
	Unknown  map[string]int
	Excluded []string
}

type row struct {
	Module, File, Operator string
	Start, Line            int
	Closure                bool
	Digest                 string
	// Vet is that go vet passed. Seen is that go test reported the test
	// skipped, or that go/ast counted one failure call fewer.
	Vet, Seen bool

	replacement string
	end         int
	test        string
}

func (r row) key() string { return fmt.Sprintf("%s %s %s %d", r.Module, r.File, r.Operator, r.Start) }

func order(r row) string {
	sum := sha256.Sum256([]byte(r.key()))
	return hex.EncodeToString(sum[:])
}

func goCommand(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	return cmd.Output()
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// copyModule copies the module out of the read-only module cache.
func copyModule(spec, into string) string {
	var got struct{ Dir string }
	out := must(goCommand(into, "mod", "download", "-json", spec))
	if err := json.Unmarshal(out, &got); err != nil {
		panic(err)
	}
	dir := must(os.MkdirTemp(into, "module"))
	if err := os.CopyFS(dir, os.DirFS(got.Dir)); err != nil {
		panic(err)
	}
	must(goCommand(dir, "mod", "download"))
	return dir
}

// testFiles is the test files of the packages that pass go vet and go test as
// they are, and the packages that do not.
func testFiles(dir string) (files, excluded []string) {
	out := must(goCommand(dir, "list", "-json=Dir,ImportPath,TestGoFiles,XTestGoFiles", "./..."))
	for dec := json.NewDecoder(strings.NewReader(string(out))); dec.More(); {
		var p struct {
			Dir, ImportPath           string
			TestGoFiles, XTestGoFiles []string
		}
		if err := dec.Decode(&p); err != nil {
			panic(err)
		}
		names := slices.Concat(p.TestGoFiles, p.XTestGoFiles)
		if len(names) == 0 {
			continue
		}
		rel := filepath.ToSlash(must(filepath.Rel(must(filepath.EvalSymlinks(dir)), must(filepath.EvalSymlinks(p.Dir)))))
		_, vet := goCommand(dir, "vet", "./"+rel)
		_, test := goCommand(dir, "test", "-count=1", "-vet=off", "./"+rel)
		if vet != nil || test != nil {
			excluded = append(excluded, rel)
			continue
		}
		for _, name := range names {
			files = append(files, path.Join(rel, name))
		}
	}
	slices.Sort(files)
	slices.Sort(excluded)
	return files, excluded
}

// place says whether at is inside a function literal, and names the top-level
// function that holds it.
func place(src []byte, at int) (closure bool, test string) {
	f := must(parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution))
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil || int(n.Pos())-1 > at || int(n.End())-1 < at {
			return n == f
		}
		switch node := n.(type) {
		case *ast.FuncDecl:
			test = node.Name.Name
		case *ast.FuncLit:
			closure = true
		}
		return true
	})
	return closure, test
}

func failureCalls(src []byte) (n int) {
	f := must(parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution))
	ast.Inspect(f, func(node ast.Node) bool {
		var expr ast.Expr
		switch s := node.(type) {
		case *ast.ExprStmt:
			expr = s.X
		case *ast.DeferStmt:
			expr = s.Call
		case *ast.GoStmt:
			expr = s.Call
		}
		if call, ok := expr.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow":
					n++
				}
			}
		}
		return true
	})
	return n
}

// skipped says whether one test or subtest logged from the line and was then
// reported as skipped.
func skipped(events []byte, file string, line int) bool {
	at := fmt.Sprintf("%s:%d:", path.Base(file), line)
	logged := map[string]bool{}
	for dec := json.NewDecoder(strings.NewReader(string(events))); dec.More(); {
		var e struct{ Action, Test, Output string }
		if err := dec.Decode(&e); err != nil {
			return false
		}
		if e.Action == "output" && strings.HasPrefix(strings.TrimSpace(e.Output), at) {
			logged[e.Test] = true
		}
		if e.Action == "skip" && logged[e.Test] {
			return true
		}
	}
	return false
}

func run(dir, scratch string, r row) row {
	src := must(os.ReadFile(filepath.Join(dir, r.File)))
	edited := slices.Concat(src[:r.Start], []byte(r.replacement), src[r.end:])
	sum := sha256.Sum256(edited)
	r.Digest = hex.EncodeToString(sum[:])[:16]
	tmp := must(os.MkdirTemp(scratch, "case"))
	defer os.RemoveAll(tmp)
	mutant := filepath.Join(tmp, "mutant.go")
	overlay := filepath.Join(tmp, "overlay.json")
	real := must(filepath.EvalSymlinks(filepath.Join(dir, r.File)))
	body := must(json.Marshal(map[string]any{"Replace": map[string]string{real: mutant}}))
	for name, data := range map[string][]byte{mutant: edited, overlay: body} {
		if err := os.WriteFile(name, data, 0o600); err != nil {
			panic(err)
		}
	}
	root := must(filepath.EvalSymlinks(dir))
	pkg := "./" + path.Dir(r.File)
	_, err := goCommand(root, "vet", "-overlay="+overlay, pkg)
	r.Vet = err == nil
	if r.Operator == "add-skip" {
		events, _ := goCommand(root, "test", "-overlay="+overlay, "-json", "-vet=off", "-count=1",
			"-timeout=2m", "-run=^"+r.test+"$", pkg)
		r.Seen = skipped(events, r.File, r.Line)
	} else {
		r.Seen = failureCalls(src)-failureCalls(edited) == 1
	}
	return r
}

func main() {
	tool, records := must(filepath.Abs(os.Args[1])), os.Args[2]
	scratch := must(os.MkdirTemp("", "lp2-61b"))
	defer os.RemoveAll(scratch)
	done := map[string]row{}
	if file, err := os.Open(records + ".work"); err == nil {
		for lines := bufio.NewScanner(file); lines.Scan(); {
			var r row
			if json.Unmarshal(lines.Bytes(), &r) == nil && r.File != "" {
				done[r.key()] = r
			}
		}
		file.Close()
	}
	log := must(os.OpenFile(records+".work", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644))
	var headers []header
	var all []row
	var mu sync.Mutex
	for _, spec := range os.Args[3:] {
		module, version, _ := strings.Cut(spec, "@")
		dir := copyModule(spec, scratch)
		h := header{Module: module, Version: version, Listed: map[string]int{}, Unknown: map[string]int{}}
		var files []string
		files, h.Excluded = testFiles(dir)
		groups := map[string][]row{}
		for _, file := range files {
			if info := must(fs.Stat(os.DirFS(dir), file)); info.IsDir() {
				continue
			}
			out := must(exec.Command(tool, "mutants", "-root", dir, file).Output())
			var listed struct {
				Mutants []struct {
					Operator, Refused string
					Line              int
					Edit              *struct {
						Start, End  int
						Replacement string
					}
				}
				Unknown []string
			}
			if err := json.Unmarshal(out, &listed); err != nil {
				panic(err)
			}
			for _, u := range listed.Unknown {
				h.Unknown[u]++
			}
			src := must(os.ReadFile(filepath.Join(dir, file)))
			for _, m := range listed.Mutants {
				if m.Edit == nil {
					h.Listed[m.Operator+" "+m.Refused]++
					continue
				}
				h.Listed[m.Operator+" edited"]++
				r := row{Module: module, File: file, Operator: m.Operator, Start: m.Edit.Start,
					Line: m.Line, end: m.Edit.End, replacement: m.Edit.Replacement}
				r.Closure, r.test = place(src, r.Start)
				group := fmt.Sprintf("%s %v", r.Operator, r.Closure)
				groups[group] = append(groups[group], r)
			}
		}
		headers = append(headers, h)
		var sample []row
		for _, g := range groups {
			slices.SortFunc(g, func(a, b row) int { return cmp.Compare(order(a), order(b)) })
			n := perPlace
			if g[0].Closure {
				n = perClosure
			}
			sample = append(sample, g[:min(n, len(g))]...)
		}
		slices.SortFunc(sample, func(a, b row) int { return cmp.Compare(order(a), order(b)) })
		limit := make(chan struct{}, workers)
		var wg sync.WaitGroup
		for _, r := range sample {
			if old, ok := done[r.key()]; ok {
				all = append(all, old)
				continue
			}
			limit <- struct{}{}
			wg.Add(1)
			go func() {
				defer func() { <-limit; wg.Done() }()
				got := run(dir, scratch, r)
				mu.Lock()
				defer mu.Unlock()
				all = append(all, got)
				fmt.Fprintf(log, "%s\n", must(json.Marshal(got)))
				if !got.Vet || !got.Seen {
					fmt.Fprintf(os.Stderr, "FAIL %s line %d vet %v seen %v\n", got.key(), got.Line, got.Vet, got.Seen)
				}
			}()
		}
		wg.Wait()
		fmt.Fprintf(os.Stderr, "%s: %d sampled\n", spec, len(sample))
	}
	log.Close()
	slices.SortFunc(all, func(a, b row) int {
		return cmp.Or(cmp.Compare(a.Module, b.Module), cmp.Compare(a.File, b.File),
			cmp.Compare(a.Start, b.Start), cmp.Compare(a.Operator, b.Operator))
	})
	slices.SortFunc(headers, func(a, b header) int { return cmp.Compare(a.Module, b.Module) })
	var out strings.Builder
	for _, h := range headers {
		fmt.Fprintf(&out, "%s\n", must(json.Marshal(h)))
		for _, r := range all {
			if r.Module == h.Module {
				line := []any{r.File, r.Operator, r.Start, r.Closure, r.Digest, r.Vet, r.Seen}
				fmt.Fprintf(&out, "%s\n", must(json.Marshal(line)))
			}
		}
	}
	if err := os.WriteFile(records, []byte(out.String()), 0o644); err != nil {
		panic(err)
	}
	if err := os.Remove(records + ".work"); err != nil {
		panic(err)
	}
}
