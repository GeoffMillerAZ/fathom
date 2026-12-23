// Command lp2-60a grades compose.ReverseGoPackages against go list on the Go
// pairs of the LX-43a review pool. See the README beside it.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const poolPath = "calibration/oracles/lang-library/lx43-review/pool.tsv"

var builds = []string{"linux/0", "linux/1", "darwin/0", "darwin/1", "windows/0", "windows/1"}

type pairRecord struct {
	Repo        string         `json:"repo"`
	Commit      string         `json:"commit"`
	Seeds       int            `json:"seeds"`
	Complete    bool           `json:"complete"`
	Stops       map[string]int `json:"stops,omitempty"`
	Reader      int            `json:"reader_dependents"`
	Native      int            `json:"native_dependents"`
	Arcs        int            `json:"arcs"`
	Tagged      int            `json:"build_tagged_arcs"`
	Missing     []string       `json:"missing,omitempty"`
	Extra       []string       `json:"extra,omitempty"`
	Unexplained []string       `json:"unexplained_extra,omitempty"`
	TestDiffer  []string       `json:"test_only_differs,omitempty"`
}

type summary struct {
	Pairs          int `json:"pairs"`
	Complete       int `json:"complete"`
	CompleteFive   int `json:"complete_with_five_dependents"`
	Missing        int `json:"complete_with_missing"`
	Extra          int `json:"complete_with_extra"`
	Unexplained    int `json:"complete_with_unexplained_extra"`
	TestDiffer     int `json:"complete_with_test_only_differs"`
	NativeOverall  int `json:"native_dependents"`
	MissingOverall int `json:"missing_dependents"`
}

type record struct {
	Pool    string       `json:"pool_sha256"`
	Go      string       `json:"go"`
	Builds  []string     `json:"builds"`
	Summary summary      `json:"summary"`
	Pairs   []pairRecord `json:"pairs"`
}

type listed struct {
	ImportPath, Dir, ForTest                     string
	Deps                                         []string
	GoFiles, CgoFiles, TestGoFiles, XTestGoFiles []string
}

func main() {
	log.SetFlags(0)
	repos := flag.String("repos", "", "directory of bare repositories NAME.git that hold both commits of every pair")
	scratch := flag.String("scratch", "", "empty directory for trees and the module cache")
	out := flag.String("out", "", "file the record is written to")
	flag.Parse()
	if *repos == "" || *scratch == "" || *out == "" {
		log.Fatal("usage: lp2-60a -repos DIR -scratch DIR -out FILE")
	}
	if err := grade(*repos, *scratch, *out); err != nil {
		log.Fatal(err)
	}
}

func grade(repos, scratch, out string) error {
	scratch, err := filepath.Abs(scratch)
	if err != nil {
		return err
	}
	if scratch, err = filepath.EvalSymlinks(scratch); err != nil {
		return err
	}
	raw, err := os.ReadFile(poolPath)
	if err != nil {
		return err
	}
	rec := record{Pool: fmt.Sprintf("%x", sha256.Sum256(raw)), Go: runtime.Version(), Builds: builds}
	for line := range strings.Lines(string(raw)) {
		row := strings.Split(strings.TrimSpace(line), "\t")
		if strings.HasPrefix(line, "#") || len(row) != 5 {
			continue
		}
		repo := filepath.Join(repos, row[0]+".git")
		if _, err := os.Stat(repo); err != nil {
			continue // The Go pairs come from three repositories. The README names them.
		}
		pair, ok, err := gradePair(repo, row[3], row[4], scratch)
		if err != nil {
			return fmt.Errorf("%s %s: %w", row[0], row[4], err)
		}
		if ok {
			pair.Repo, pair.Commit = row[0], row[4]
			log.Printf("%s %.12s complete=%t reader=%d native=%d missing=%d extra=%d unexplained=%d stops=%v",
				pair.Repo, pair.Commit, pair.Complete, pair.Reader, pair.Native, len(pair.Missing), len(pair.Extra), len(pair.Unexplained), pair.Stops)
			rec.Pairs = append(rec.Pairs, pair)
		}
	}
	for _, p := range rec.Pairs {
		s := &rec.Summary
		s.Pairs++
		if !p.Complete {
			continue
		}
		s.Complete++
		s.NativeOverall += p.Native
		s.MissingOverall += len(p.Missing)
		for _, c := range []struct {
			hit   bool
			count *int
		}{{p.Native >= 5, &s.CompleteFive}, {len(p.Missing) > 0, &s.Missing}, {len(p.Extra) > 0, &s.Extra}, {len(p.Unexplained) > 0, &s.Unexplained}, {len(p.TestDiffer) > 0, &s.TestDiffer}} {
			if c.hit {
				*c.count++
			}
		}
	}
	data, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(data, '\n'), 0o644)
}

func gradePair(repo, old, commit, scratch string) (pairRecord, bool, error) {
	var pair pairRecord
	diff, err := exec.Command("git", "-C", repo, "diff", "--no-renames", "--name-only", "--diff-filter=AMT", "-z", old, commit).Output()
	if err != nil {
		return pair, false, err
	}
	var seeds []string
	for name := range strings.SplitSeq(string(diff), "\x00") {
		if strings.HasSuffix(name, ".go") {
			seeds = append(seeds, name)
		}
	}
	if len(seeds) == 0 {
		return pair, false, nil
	}
	tree := filepath.Join(scratch, "tree")
	if err := errors.Join(os.RemoveAll(tree), os.MkdirAll(tree, 0o755)); err != nil {
		return pair, false, err
	}
	archive := exec.Command("git", "-C", repo, "archive", commit)
	untar := exec.Command("tar", "-x", "-C", tree)
	if untar.Stdin, err = archive.StdoutPipe(); err != nil {
		return pair, false, err
	}
	if err := errors.Join(archive.Start(), untar.Run(), archive.Wait()); err != nil {
		return pair, false, err
	}

	root, err := os.OpenRoot(tree)
	if err != nil {
		return pair, false, err
	}
	defer root.Close()
	limits := compose.Limits{Entries: 16384, Files: 4096, Bytes: 64 << 20, FileBytes: lang.DefaultMaxFileBytes}
	got, err := compose.ReverseGoPackages(context.Background(), root, seeds, limits)
	if err != nil {
		return pair, false, err
	}
	targets, own := map[string]bool{}, map[string]bool{}
	for _, seed := range seeds {
		own[path.Dir(seed)] = true
		if base := path.Base(seed); !strings.HasSuffix(base, "_test.go") && !strings.HasPrefix(base, "_") && !strings.HasPrefix(base, ".") {
			targets[path.Dir(seed)] = true
		}
	}
	native, used, err := nativeDependents(tree, filepath.Join(scratch, "modcache"), targets)
	if err != nil {
		return pair, false, err
	}
	pair.Seeds, pair.Complete, pair.Arcs = len(seeds), got.Complete, len(got.Arcs)
	for _, s := range got.Stoppers {
		if pair.Stops == nil {
			pair.Stops = map[string]int{}
		}
		pair.Stops[s.Code]++
	}
	reader := map[string]bool{}
	for _, p := range got.Packages {
		if !own[p.Path] {
			reader[p.Path] = p.TestOnly
		}
	}
	for _, a := range got.Arcs {
		if a.BuildTagged {
			pair.Tagged++
		}
	}
	// The same walk over the files some listed build uses explains each extra.
	inBuilds := walk(got.Arcs, targets, used)
	pair.Reader, pair.Native = len(reader), 0
	for _, dir := range slices.Sorted(maps.Keys(native)) {
		if own[dir] {
			continue
		}
		pair.Native++
		if _, ok := reader[dir]; !ok {
			pair.Missing = append(pair.Missing, dir)
		} else if test, ok := inBuilds[dir]; !ok || test != native[dir] {
			pair.TestDiffer = append(pair.TestDiffer, dir)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(reader)) {
		if _, ok := native[dir]; !ok {
			pair.Extra = append(pair.Extra, dir)
			if _, ok := inBuilds[dir]; ok {
				pair.Unexplained = append(pair.Unexplained, dir)
			}
		}
	}
	return pair, true, nil
}

// walk follows the arcs of used files from the targets. The value says only
// tests reach the folder.
func walk(arcs []compose.GoPackageArc, targets, used map[string]bool) map[string]bool {
	reached := map[string]bool{}
	for dir := range targets {
		reached[dir] = false
	}
	for changed := true; changed; {
		changed = false
		for _, a := range arcs {
			if test, ok := reached[a.To]; !ok || test || !used[a.File] {
				continue
			}
			if was, ok := reached[a.From]; !ok || (was && !a.Test) {
				reached[a.From] = a.Test
				changed = true
			}
		}
	}
	return reached
}

// nativeDependents runs go list in every module over every folder that holds a
// Go file, in six builds, and takes the union. Folders are the identity, so a
// package a module takes at a required version is not the tree folder.
func nativeDependents(tree, cache string, targets map[string]bool) (dependents, used map[string]bool, err error) {
	modules := map[string]map[string]bool{}
	err = filepath.WalkDir(tree, func(name string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".go") {
			return err
		}
		module := filepath.Dir(name)
		for module != tree {
			if _, err := os.Stat(filepath.Join(module, "go.mod")); err == nil {
				break
			}
			module = filepath.Dir(module)
		}
		rel, err := filepath.Rel(module, filepath.Dir(name))
		if modules[module] == nil {
			modules[module] = map[string]bool{}
		}
		modules[module]["./"+filepath.ToSlash(rel)] = true
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	dependents, used = map[string]bool{}, map[string]bool{}
	for _, module := range slices.Sorted(maps.Keys(modules)) {
		lists, errs := make([]map[string]*listed, len(builds)), make([]error, len(builds))
		var group sync.WaitGroup
		slots := make(chan struct{}, 3)
		for i, build := range builds {
			group.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				lists[i], errs[i] = goList(module, build, cache, slices.Sorted(maps.Keys(modules[module])))
			})
		}
		group.Wait()
		if err := errors.Join(errs...); err != nil {
			return nil, nil, err
		}
		for _, packages := range lists {
			inTree := func(dir string) (string, bool) {
				rel, err := filepath.Rel(tree, dir)
				return filepath.ToSlash(rel), dir != "" && err == nil && filepath.IsLocal(rel)
			}
			hits := map[string]bool{}
			for name, p := range packages {
				if dir, ok := inTree(p.Dir); ok {
					hits[name] = targets[dir]
					for _, file := range slices.Concat(p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles) {
						if !filepath.IsAbs(file) {
							used[path.Join(dir, file)] = true
						}
					}
				}
			}
			for _, p := range packages {
				test, dir := strings.HasSuffix(p.ImportPath, ".test"), p.Dir
				if p.ForTest != "" {
					// A variant is built for the tests of ForTest only.
					if test = true; packages[p.ForTest] == nil {
						return nil, nil, fmt.Errorf("%s: no package %s", p.ImportPath, p.ForTest)
					}
					dir = packages[p.ForTest].Dir
				}
				rel, ok := inTree(dir)
				if !ok || !slices.ContainsFunc(p.Deps, func(d string) bool { return hits[d] }) {
					continue
				}
				was, seen := dependents[rel]
				dependents[rel] = test && (!seen || was)
			}
		}
	}
	return dependents, used, nil
}

// goList answers offline from the scratch module cache. A module the cache does
// not hold is fetched by one run through the proxy, and the answer is read again.
func goList(module, build, cache string, dirs []string) (map[string]*listed, error) {
	goos, cgo, _ := strings.Cut(build, "/")
	args := append([]string{"list", "-e", "-deps", "-test", "-json=ImportPath,Dir,ForTest,Deps,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,Error"}, dirs...)
	list := func(proxy ...string) ([]byte, string, error) {
		cmd := exec.Command("go", args...)
		cmd.Dir = module
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED="+cgo, "GOWORK=", "GOFLAGS=-modcacherw", "GOTOOLCHAIN=local", "GOMODCACHE="+cache)
		cmd.Env = append(cmd.Env, proxy...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		raw, err := cmd.Output()
		return raw, stderr.String(), err
	}
	const absent = "module lookup disabled by GOPROXY=off"
	raw, stderr, err := list("GOPROXY=off")
	if strings.Contains(stderr, absent) || bytes.Contains(raw, []byte(absent)) {
		list()
		raw, stderr, err = list("GOPROXY=off")
	}
	if err != nil {
		return nil, fmt.Errorf("go list for %s: %w: %s", build, err, stderr)
	}
	if n := bytes.Count(raw, []byte(absent)); n > 0 {
		return nil, fmt.Errorf("go list for %s: %d packages come from modules that were not fetched", build, n)
	}
	packages := map[string]*listed{}
	for dec := json.NewDecoder(bytes.NewReader(raw)); ; {
		p := &listed{}
		if err := dec.Decode(p); err == io.EOF {
			return packages, nil
		} else if err != nil {
			return nil, err
		}
		packages[cmp.Or(p.ImportPath, p.Dir)] = p
	}
}
