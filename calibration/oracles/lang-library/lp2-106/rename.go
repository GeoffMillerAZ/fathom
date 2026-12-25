//go:build ignore

// rename is the LP2-106 rename proof. For definitions declared once in a CUE
// module it rewrites exactly the ranges `fathom-lang occurrences` reports to a
// fresh name, on a copy, and runs `cue eval` per package before and after.
//
//	go run rename.go LABEL MODULE_DIR FATHOM_LANG SCRATCH_DIR COUNT
//
// The names are the first COUNT, by SHA-256 of LABEL and name, that are declared
// once outside cue.mod in a package that evaluates before the rename. Each
// case is appended to SCRATCH_DIR/LABEL.jsonl and is not run again.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"
)

type pkg struct{ dir, name, target string }

type result struct {
	Name         string
	Ranges       int
	Files        int
	Failed       []string // packages that evaluated before and not after
	ControlFails bool     // control: some package fails when only the declaration is renamed
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func eval(root string, p pkg) bool {
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	defer stop()
	c := exec.CommandContext(ctx, "cue", "eval", p.target)
	c.Dir = root
	return c.Run() == nil
}

func main() {
	label, module, binary, scratch := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	count, err := strconv.Atoi(os.Args[5])
	check(err)
	packages := map[string]pkg{}
	declared := map[string]int{}
	home := map[string]string{} // name -> package key of its declaration
	declAt := map[string]struct {
		file  string
		start int
	}{}
	check(filepath.WalkDir(module, func(path string, d fs.DirEntry, err error) error {
		check(err)
		rel, _ := filepath.Rel(module, path)
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "cue.mod")); err == nil && rel != "." {
				return filepath.SkipDir // another module
			}
			return nil
		}
		if filepath.Ext(path) != ".cue" || !d.Type().IsRegular() {
			return nil
		}
		f, err := parser.ParseFile(path, nil)
		if err != nil {
			return nil
		}
		slash := "/" + filepath.ToSlash(rel)
		vendored := strings.Contains(slash, "/cue.mod/")
		key := ""
		if !vendored && !strings.Contains(slash, "/testdata/") && !strings.Contains(slash, "/_") && !strings.Contains(slash, "/.") {
			dir := "./" + filepath.ToSlash(filepath.Dir(rel))
			if n := f.PackageName(); n != "" {
				key = dir + ":" + n
				packages[key] = pkg{dir, n, key}
			} else {
				key = "./" + filepath.ToSlash(rel)
				packages[key] = pkg{dir, "", key}
			}
		}
		ast.Walk(f, func(node ast.Node) bool {
			if field, ok := node.(*ast.Field); ok {
				if id, ok := field.Label.(*ast.Ident); ok && strings.HasPrefix(id.Name, "#") {
					declared[id.Name]++
					home[id.Name] = key
					declAt[id.Name] = struct {
						file  string
						start int
					}{rel, id.Pos().Offset()}
				}
			}
			return true
		}, nil)
		return nil
	}))
	keys := make([]string, 0, len(packages))
	for k := range packages {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var passing []pkg
	ok := map[string]bool{}
	cost := map[string]time.Duration{}
	for _, k := range keys {
		started := time.Now()
		if eval(module, packages[k]) {
			cost[k] = time.Since(started)
			passing, ok[k] = append(passing, packages[k]), true
		}
	}
	// The control stops at its first failure, so the cheap packages go first.
	cheapest := slices.Clone(passing)
	slices.SortFunc(cheapest, func(a, b pkg) int { return cmp.Compare(cost[a.target], cost[b.target]) })
	var names []string
	for n, count := range declared {
		if count == 1 && ok[home[n]] {
			names = append(names, n)
		}
	}
	digest := func(n string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(label+" "+n))) }
	slices.SortFunc(names, func(a, b string) int { return cmp.Compare(digest(a), digest(b)) })
	fmt.Printf("%s: packages %d, evaluating %d, eligible names %d\n", label, len(packages), len(passing), len(names))
	names = names[:min(count, len(names))]

	log := filepath.Join(scratch, label+".jsonl")
	done := map[string]bool{}
	if old, err := os.ReadFile(log); err == nil {
		for s := bufio.NewScanner(bytes.NewReader(old)); s.Scan(); {
			var r result
			check(json.Unmarshal(s.Bytes(), &r))
			done[r.Name] = true
		}
	}
	for _, name := range names {
		if done[name] {
			continue
		}
		started := time.Now()
		work := filepath.Join(scratch, label+"-work")
		reset := func() {
			check(os.RemoveAll(work))
			check(exec.Command("cp", "-R", module, work).Run())
		}
		failing := func() []string {
			out := []string{}
			for _, p := range passing {
				if !eval(work, p) {
					out = append(out, p.target)
				}
			}
			return out
		}
		reset()
		c := exec.Command(binary, "occurrences", "-root", work, name)
		out, _ := c.Output() // exit 1 names skipped files; the rows still hold
		r := result{Name: name}
		for s := bufio.NewScanner(bytes.NewReader(out)); s.Scan(); {
			var row struct {
				Path    string
				Dialect string
				Ranges  []struct {
					Start int `json:"start_byte"`
					End   int `json:"end_byte"`
				}
			}
			check(json.Unmarshal(s.Bytes(), &row))
			if row.Dialect != "cue" || len(row.Ranges) == 0 {
				continue
			}
			path := filepath.Join(work, row.Path)
			src, err := os.ReadFile(path)
			check(err)
			for i := len(row.Ranges) - 1; i >= 0; i-- {
				a, b := row.Ranges[i].Start, row.Ranges[i].End
				if string(src[a:b]) != name {
					panic("a range does not hold the name")
				}
				src = slices.Concat(src[:a], []byte(name+"Zzq"), src[b:])
			}
			check(os.WriteFile(path, src, 0o644))
			r.Files++
			r.Ranges += len(row.Ranges)
		}
		r.Failed = failing()
		reset()
		at := declAt[name]
		src, err := os.ReadFile(filepath.Join(work, at.file))
		check(err)
		src = slices.Concat(src[:at.start+len(name)], []byte("Zzq"), src[at.start+len(name):])
		check(os.WriteFile(filepath.Join(work, at.file), src, 0o644))
		r.ControlFails = slices.ContainsFunc(cheapest, func(p pkg) bool { return !eval(work, p) })
		line, err := json.Marshal(r)
		check(err)
		f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		check(err)
		_, err = f.Write(append(line, '\n'))
		check(err)
		check(f.Close())
		fmt.Printf("%s ranges %d files %d failed %d control %t (%s)\n", digest(name)[:8], r.Ranges, r.Files, len(r.Failed), r.ControlFails, time.Since(started).Round(time.Second))
	}
}
