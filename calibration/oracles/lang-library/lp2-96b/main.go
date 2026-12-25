// Command lp2-96b grades compose.GoReading.Affected against go list, one
// changed file per package. See the README beside it.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type listed struct {
	ImportPath, Dir, ForTest                             string
	Deps, GoFiles, TestGoFiles, XTestGoFiles, EmbedFiles []string
	Error                                                *struct{ Err string }
}

type caseRecord struct {
	Seed       string   `json:"seed"`
	Kind       string   `json:"kind"` // go or embed
	Go         int      `json:"go_test_packages"`
	Core       int      `json:"core_test_packages"`
	Missed     []string `json:"missed,omitempty"`
	MissedCore []string `json:"missed_by_core,omitempty"`
	Stops      []string `json:"stop_codes,omitempty"`
}

type treeRecord struct {
	Tree          string         `json:"tree"`
	Commit        string         `json:"commit"`
	Modules       int            `json:"modules"`
	Unlisted      []string       `json:"modules_go_list_refused,omitempty"`
	Packages      int            `json:"packages"`
	ListErrors    int            `json:"go_list_package_errors"`
	FilesRead     int            `json:"files_read"`
	Skipped       map[string]int `json:"skipped"`
	Cases         int            `json:"cases"`
	EmbedCases    int            `json:"embed_cases"`
	Missed        int            `json:"missed_test_packages"`
	MissedByCore  int            `json:"missed_by_core"`
	MedianGo      float64        `json:"median_go_test_packages"`
	MedianCore    float64        `json:"median_core_test_packages"`
	StopCodes     map[string]int `json:"cases_by_stop_code"`
	CasesWithMiss []caseRecord   `json:"cases_with_a_miss"`
}

type seed struct{ file, kind, folder string }

func main() {
	var trees []string
	flag.Func("tree", "NAME=DIR, repeatable", func(v string) error { trees = append(trees, v); return nil })
	work := flag.String("work", "", "scratch folder for go list output and finished cases")
	out := flag.String("out", "", "record file")
	limit := flag.Int("limit", 0, "stop after this many cases of each tree (0 is all)")
	flag.Parse()
	if len(trees) == 0 || *work == "" || *out == "" {
		log.Fatal("want -tree, -work and -out")
	}
	var records []treeRecord
	for _, t := range trees {
		name, dir, ok := strings.Cut(t, "=")
		if !ok {
			log.Fatalf("%q: want NAME=DIR", t)
		}
		records = append(records, grade(name, dir, *work, *limit))
	}
	data, err := json.MarshalIndent(records, "", "  ")
	check(err)
	check(os.WriteFile(*out, append(data, '\n'), 0o644))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func modules(root string) []string {
	var out []string
	check(filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if n := e.Name(); e.IsDir() && p != root && (n == "testdata" || n == "vendor" || n == "workspace" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_")) {
			return filepath.SkipDir
		}
		if e.Name() == "go.mod" {
			out = append(out, filepath.Dir(p))
		}
		return nil
	}))
	return out
}

// goList runs go list once per module and keeps its output.
// A module that go list refuses, such as one that needs go mod tidy, gives an
// error.
func goList(dir, cache string) ([]listed, error) {
	raw, err := os.ReadFile(cache)
	if errors.Is(err, fs.ErrNotExist) {
		cmd := exec.Command("go", "list", "-e", "-test", "-deps",
			"-json=ImportPath,Dir,ForTest,Deps,GoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,Error", "./...")
		cmd.Dir, cmd.Stderr = dir, os.Stderr
		// The module's own go.work applies.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "GOWORK=") })
		if raw, err = cmd.Output(); err != nil {
			return nil, err
		}
		check(os.WriteFile(cache+".part", raw, 0o644))
		check(os.Rename(cache+".part", cache))
	} else {
		check(err)
	}
	var out []listed
	for dec := json.NewDecoder(bytes.NewReader(raw)); ; {
		var p listed
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return out, nil
		} else {
			check(err)
		}
		out = append(out, p)
	}
}

func grade(name, dir, work string, limit int) treeRecord {
	root, err := filepath.Abs(dir)
	check(err)
	root, err = filepath.EvalSymlinks(root)
	check(err)
	commit, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	check(err)
	rec := treeRecord{Tree: name, Commit: strings.TrimSpace(string(commit)), Skipped: map[string]int{}, StopCodes: map[string]int{}, CasesWithMiss: []caseRecord{}}

	folder := func(abs string) (string, bool) {
		rel, err := filepath.Rel(root, abs)
		if err != nil || abs == "" || !filepath.IsLocal(rel) {
			return "", false
		}
		return filepath.ToSlash(rel), true
	}
	truth := map[string]map[string]bool{} // folder to the test folders that build it
	goSeeds, embedSeeds := map[string]string{}, map[string]string{}
	broken := map[string]bool{}
	for i, mod := range modules(root) {
		rec.Modules++
		pkgs, err := goList(mod, filepath.Join(work, name+"-"+strings.ReplaceAll(filepath.ToSlash(strings.TrimPrefix(mod, root)), "/", "_")+".list.json"))
		if err != nil {
			at, _ := folder(mod)
			rec.Unlisted = append(rec.Unlisted, at)
			continue
		}
		log.Printf("%s: module %d listed", name, i+1)
		dirs := map[string]string{}
		for _, p := range pkgs {
			if d, ok := folder(p.Dir); ok {
				dirs[p.ImportPath] = d
				if p.Error != nil {
					broken[p.ImportPath] = true
				}
			}
		}
		for _, p := range pkgs {
			d, ok := folder(p.Dir)
			if !ok {
				continue
			}
			if strings.HasSuffix(p.ImportPath, ".test") && p.ForTest == "" {
				for _, dep := range append(p.Deps, strings.TrimSuffix(p.ImportPath, ".test")) {
					if at, ok := dirs[dep]; ok {
						if truth[at] == nil {
							truth[at] = map[string]bool{}
						}
						truth[at][d] = true
					}
				}
				continue
			}
			if p.ForTest != "" {
				continue
			}
			files := slices.Sorted(slices.Values(p.GoFiles))
			if len(files) == 0 {
				files = slices.Sorted(slices.Values(append(p.TestGoFiles, p.XTestGoFiles...)))
			}
			if len(files) > 0 {
				goSeeds[d] = path.Join(d, files[0])
			}
			if len(p.EmbedFiles) > 0 {
				embedSeeds[d] = path.Join(d, slices.Sorted(slices.Values(p.EmbedFiles))[0])
			}
		}
	}
	rec.ListErrors, rec.Packages = len(broken), len(goSeeds)

	var seeds []seed
	for _, d := range slices.Sorted(maps.Keys(goSeeds)) {
		seeds = append(seeds, seed{goSeeds[d], "go", d})
	}
	for _, d := range slices.Sorted(maps.Keys(embedSeeds)) {
		seeds = append(seeds, seed{embedSeeds[d], "embed", d})
	}
	if limit > 0 && limit < len(seeds) {
		seeds = seeds[:limit]
	}

	done := map[string]caseRecord{}
	saved := filepath.Join(work, name+".cases.jsonl")
	if f, err := os.Open(saved); err == nil {
		for s := bufio.NewScanner(f); s.Scan(); {
			var c caseRecord
			if json.Unmarshal(s.Bytes(), &c) == nil {
				done[c.Kind+" "+c.Seed] = c
			}
		}
		check(f.Close())
	}
	appendTo, err := os.OpenFile(saved, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	check(err)
	defer appendTo.Close()

	repo, err := os.OpenRoot(root)
	check(err)
	defer repo.Close()
	b := lang.DefaultTreeBounds()
	ctx := context.Background()
	reading, err := compose.ReadGoReading(ctx, repo, "", compose.Limits{Entries: b.Entries, Files: b.Files, Bytes: b.Bytes})
	check(err)
	var goCounts, coreCounts []int
	for i, s := range seeds {
		c, ok := done[s.kind+" "+s.file]
		if !ok || i == 0 {
			got, err := reading.Affected(ctx, []string{s.file}, nil)
			check(err)
			if i == 0 {
				rec.FilesRead = got.FilesRead
				for _, skip := range got.Skipped {
					rec.Skipped[skip.Reason]++
				}
			}
			c = caseRecord{Seed: s.file, Kind: s.kind, Go: len(truth[s.folder])}
			core, all := map[string]bool{}, map[string]bool{}
			for _, f := range got.Core {
				if strings.HasSuffix(f.Path, "_test.go") {
					core[path.Dir(f.Path)], all[path.Dir(f.Path)] = true, true
				}
			}
			for _, f := range got.Widened {
				if strings.HasSuffix(f.Path, "_test.go") {
					all[path.Dir(f.Path)] = true
				}
			}
			c.Core = len(core)
			for _, want := range slices.Sorted(maps.Keys(truth[s.folder])) {
				if !all[want] {
					c.Missed = append(c.Missed, want)
				}
				if !core[want] {
					c.MissedCore = append(c.MissedCore, want)
				}
			}
			for _, st := range got.Stoppers {
				for _, stop := range st.Stops {
					c.Stops = append(c.Stops, stop.Code)
				}
			}
			slices.Sort(c.Stops)
			c.Stops = slices.Compact(c.Stops)
			if !ok {
				line, err := json.Marshal(c)
				check(err)
				_, err = appendTo.Write(append(line, '\n'))
				check(err)
			}
		}
		rec.Cases++
		rec.Missed += len(c.Missed)
		rec.MissedByCore += len(c.MissedCore)
		for _, code := range c.Stops {
			rec.StopCodes[code]++
		}
		if len(c.Missed) > 0 {
			rec.CasesWithMiss = append(rec.CasesWithMiss, c)
		}
		if s.kind == "embed" {
			rec.EmbedCases++
			continue
		}
		goCounts, coreCounts = append(goCounts, c.Go), append(coreCounts, c.Core)
	}
	rec.MedianGo, rec.MedianCore = median(goCounts), median(coreCounts)
	log.Printf("%s: %d cases, missed %d, by core %d, median %v go %v core", name, rec.Cases, rec.Missed, rec.MissedByCore, rec.MedianGo, rec.MedianCore)
	return rec
}

func median(v []int) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return float64(v[(len(v)-1)/2]+v[len(v)/2]) / 2
}
