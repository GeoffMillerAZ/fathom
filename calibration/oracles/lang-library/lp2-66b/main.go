// Command lp2-66b reads the needed set of LP2-66a by building from it. The
// files of a complete set are copied into an empty tree beside the subject's
// installed packages, and the pinned compiler runs on the target there and in
// the full tree.
//
//	lp2-66b sets WORK    the product reads the clean clones
//	lp2-66b gate WORK    the compiler compiles each full tree
//	lp2-66b grade WORK   both builds of each sampled target, resumable
//	lp2-66b report WORK  the counts and digests
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const (
	workers = 2
	// compilerSHA256 is the pin of calibration/oracles/deps-tsjs/pins.json.
	compilerSHA256 = "569177652966bd528c319171c7dd22860dbf72bde116cbc4f644f1d02bb12e39"
)

type pins struct {
	WithSourceCap int       `json:"withSourceCap"`
	SourcelessCap int       `json:"sourcelessCap"`
	Subjects      []subject `json:"subjects"`
}

type subject struct {
	Name     string   `json:"name"`
	Language string   `json:"language"`
	Prefixes []string `json:"prefixes"`
	Project  string   `json:"project"`
	// Round is zero for the first reading. Only the latest round is run.
	Round int `json:"round,omitempty"`
}

func latest(p pins) int {
	round := 0
	for _, s := range p.Subjects {
		round = max(round, s.Round)
	}
	return round
}

func current(p pins) []subject {
	return slices.DeleteFunc(slices.Clone(p.Subjects), func(s subject) bool { return s.Round != latest(p) })
}

// earlier is the stored results of the rounds before the latest, in pin order.
func earlier(p pins, stored []result) ([]result, error) {
	out := []result{}
	for _, s := range p.Subjects {
		if s.Round == latest(p) {
			continue
		}
		i := slices.IndexFunc(stored, func(r result) bool { return r.Subject == s.Name })
		if i < 0 {
			return nil, fmt.Errorf("%s: no stored result of its round", s.Name)
		}
		out = append(out, stored[i])
	}
	return out, nil
}

type set struct {
	Target   string   `json:"target"`
	Language string   `json:"language"`
	Files    []string `json:"files"`
	// Sources are the needed script files that are not configuration.
	Sources []string `json:"sources"`
}

type subjectSets struct {
	Targets    map[string]int `json:"targets"`
	Complete   map[string]int `json:"complete"`
	WithSource map[string]int `json:"withSource"`
	// Stoppers counts, by class, the unproven targets that reach one.
	Stoppers map[string]int `json:"stoppers"`
	Sets     []set          `json:"sets"`
}

type outcome struct {
	Subject  string `json:"subject"`
	Target   string `json:"target"`
	Language string `json:"language"`
	Source   bool   `json:"source"`
	// SameFiles and SameDiagnostics compare the copy with the full tree.
	SameFiles       bool     `json:"sameFiles"`
	SameDiagnostics bool     `json:"sameDiagnostics"`
	MissingFiles    []string `json:"missingFiles,omitempty"`
	ExtraFiles      []string `json:"extraFiles,omitempty"`
	// Codes are the diagnostics on one side only, as CODE path:line.
	Codes []string `json:"codes,omitempty"`
	// Detected is the control: the copy without one needed source file lists
	// fewer files or reports a new diagnostic.
	Detected bool   `json:"detected"`
	Error    string `json:"error,omitempty"`
}

var scripts = []string{".cjs", ".cts", ".js", ".jsx", ".mjs", ".mts", ".ts", ".tsx"}

func script(p string) bool { return slices.Contains(scripts, path.Ext(p)) }

func language(p string) string {
	if strings.Contains(path.Ext(p), "t") {
		return "typescript"
	}
	return "javascript"
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// sample is the fixed rule: the first cap items in the order of the digest of
// their name.
func sample[T any](items []T, limit int, name func(T) string) []T {
	out := slices.Clone(items)
	slices.SortFunc(out, func(a, b T) int { return strings.Compare(digest(name(a)), digest(name(b))) })
	return out[:min(limit, len(out))]
}

func readJSON(file string, v any) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func writeJSON(file string, v any) error {
	raw, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(raw, '\n'), 0o600)
}

func needed(ctx context.Context, root string, s subject) (subjectSets, error) {
	out := subjectSets{Targets: map[string]int{}, Complete: map[string]int{}, WithSource: map[string]int{}, Stoppers: map[string]int{}}
	reader, err := deps.New()
	if err != nil {
		return out, err
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return out, err
	}
	defer repo.Close()
	limits := compose.Limits{Entries: 1 << 18, Files: 1 << 17, Bytes: 1 << 30, FileBytes: 4 << 20}
	tree, build, err := compose.Load(ctx, repo, compose.LoadOptions{ReadOptions: compose.ReadOptions{Kinds: compose.NeededKinds(), Limits: limits, Reader: reader}})
	if err != nil {
		return out, err
	}
	for _, p := range tree.Inventory {
		if !script(p) || !slices.ContainsFunc(s.Prefixes, func(x string) bool { return strings.HasPrefix(p, x) }) {
			continue
		}
		got, err := compose.ComputeNeeded(repo.FS(), tree, build, p)
		if err != nil {
			return out, err
		}
		lang := language(p)
		out.Targets[lang]++
		if got.Set != compose.NeededComplete {
			classes := map[string]bool{}
			for _, stopper := range got.Stoppers {
				for _, stop := range stopper.Stops {
					classes[lang+" "+stop.Code] = true
				}
			}
			for class := range classes {
				out.Stoppers[class]++
			}
			continue
		}
		one := set{Target: p, Language: lang, Files: []string{}, Sources: []string{}}
		for _, f := range got.Files {
			one.Files = append(one.Files, f.Path)
			if f.Reason != "configuration" && script(f.Path) {
				one.Sources = append(one.Sources, f.Path)
			}
		}
		out.Complete[lang]++
		if len(one.Sources) > 0 {
			out.WithSource[lang]++
		}
		out.Sets = append(out.Sets, one)
	}
	return out, nil
}

type tsc struct{ bin string }

func newTSC(work string) (tsc, error) {
	lib := filepath.Join(work, "ts", "package", "lib")
	raw, err := os.ReadFile(filepath.Join(lib, "typescript.js"))
	if err != nil {
		return tsc{}, err
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != compilerSHA256 {
		return tsc{}, errors.New("the compiler is not the pinned one")
	}
	return tsc{bin: filepath.Join(lib, "tsc.js")}, nil
}

func (c tsc) run(ctx context.Context, dir string, args ...string) (string, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", append([]string{c.bin, "--noEmit", "--pretty", "false"}, args...)...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil && exit.ExitCode() > 0 && exit.ExitCode() < 4 {
		return out.String(), exit.ExitCode(), nil
	}
	return out.String(), 0, err
}

// place names a compiler path: its position inside root, "leak:" plus its
// position when a build of the copy reached the full tree, else the path under
// the nearest node_modules.
func place(file, root, full string) (name string, tree bool) {
	file = filepath.ToSlash(file)
	for _, base := range []string{root, full} {
		rel, ok := strings.CutPrefix(file, filepath.ToSlash(base)+"/")
		if !ok {
			continue
		}
		if slices.Contains(strings.Split(rel, "/"), "node_modules") {
			return rel, false
		}
		if base != root {
			return "leak:" + rel, true
		}
		return rel, true
	}
	return "outside:" + path.Base(file), false
}

func treeFiles(listing, root, full string) []string {
	out := []string{}
	for line := range strings.Lines(listing) {
		line = strings.TrimSpace(line)
		if !filepath.IsAbs(line) {
			continue
		}
		if name, tree := place(line, root, full); tree && !strings.HasPrefix(path.Base(name), "tsconfig.lp266b") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var (
	located = regexp.MustCompile(`^(.+?)\((\d+),\d+\): error (TS\d+):`)
	global  = regexp.MustCompile(`^error (TS\d+):`)
)

// diagnostics is each diagnostic as code, file and line. Messages are dropped.
func diagnostics(output, root, full string) []string {
	out := []string{}
	for line := range strings.Lines(output) {
		if m := located.FindStringSubmatch(line); m != nil {
			file := filepath.FromSlash(m[1])
			if !filepath.IsAbs(file) {
				file = filepath.Join(root, file)
			}
			name, _ := place(file, root, full)
			out = append(out, m[3]+" "+name+":"+m[2])
		} else if m := global.FindStringSubmatch(line); m != nil {
			out = append(out, m[1])
		}
	}
	slices.Sort(out)
	return out
}

// minus is the entries of a that b does not have, counting repeats.
func minus(a, b []string) []string {
	have := map[string]int{}
	for _, x := range b {
		have[x]++
	}
	var out []string
	for _, x := range a {
		if have[x] > 0 {
			have[x]--
			continue
		}
		out = append(out, x)
	}
	return out
}

// wrapper writes the configuration that compiles one target under the options
// of its nearest configuration. Both trees get the same text.
func wrapper(full, root, target, name string) (string, error) {
	dir, extends := path.Dir(target), ""
	for ; extends == ""; dir = path.Dir(dir) {
		for _, c := range []string{"tsconfig.json", "jsconfig.json"} {
			if _, err := os.Stat(filepath.Join(full, dir, c)); err == nil && extends == "" {
				extends = "./" + c
			}
		}
		if extends != "" || dir == "." {
			break
		}
	}
	options := map[string]any{"noEmit": true, "allowJs": true, "ignoreDeprecations": "6.0", "composite": false, "incremental": false}
	config := map[string]any{"compilerOptions": options, "include": []string{}}
	if extends != "" {
		config["extends"] = extends
	} else {
		dir = "."
		options["module"], options["moduleResolution"], options["types"] = "node16", "node16", []string{}
	}
	rel, err := filepath.Rel(filepath.FromSlash(dir), filepath.FromSlash(target))
	if err != nil {
		return "", err
	}
	config["files"] = []string{"./" + filepath.ToSlash(rel)}
	file := filepath.Join(root, dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return "", err
	}
	return file, writeJSON(file, config)
}

// link puts the installed packages of full beside the copy. No package is
// copied. A workspace link that points into the tree points into the copy.
func link(full, root string) error {
	return filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || d.Name() != "node_modules" {
			if err == nil && d.IsDir() && d.Name() == ".git" {
				return fs.SkipDir
			}
			return err
		}
		rel, err := filepath.Rel(full, p)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Dir(filepath.Join(root, rel))); err == nil {
			if err := linkEntries(full, root, rel); err != nil {
				return err
			}
		}
		return fs.SkipDir
	})
}

func linkEntries(full, root, rel string) error {
	if err := os.MkdirAll(filepath.Join(root, rel), 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(full, rel))
	if err != nil {
		return err
	}
	for _, e := range entries {
		at := filepath.Join(rel, e.Name())
		if e.IsDir() && strings.HasPrefix(e.Name(), "@") {
			if err := linkEntries(full, root, at); err != nil {
				return err
			}
			continue
		}
		to := filepath.Join(full, at)
		if e.Type()&fs.ModeSymlink != 0 {
			if real, err := filepath.EvalSymlinks(to); err == nil {
				if name, tree := place(real, full, full); tree {
					to = filepath.Join(root, name)
				}
			}
		}
		if err := os.Symlink(to, filepath.Join(root, at)); err != nil {
			return err
		}
	}
	return nil
}

func copyFiles(full, root string, files []string) error {
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(full, f))
		if err != nil {
			return err
		}
		to := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(to, raw, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func build(ctx context.Context, c tsc, full, root, config string) (files, diags []string, err error) {
	listing, _, err := c.run(ctx, root, "-p", config, "--listFilesOnly")
	if err != nil {
		return nil, nil, err
	}
	output, _, err := c.run(ctx, root, "-p", config)
	if err != nil {
		return nil, nil, err
	}
	return treeFiles(listing, root, full), diagnostics(output, root, full), nil
}

// readCase builds one target in the full tree, in the copy and in the copy
// without one needed source file.
func readCase(ctx context.Context, c tsc, full, scratch string, s set, worker int) (outcome, error) {
	out := outcome{Target: s.Target, Language: s.Language, Source: len(s.Sources) > 0}
	name := fmt.Sprintf("tsconfig.lp266b-%d.json", worker)
	root := filepath.Join(scratch, fmt.Sprintf("copy-%d", worker))
	if err := os.RemoveAll(root); err != nil {
		return out, err
	}
	if err := copyFiles(full, root, append([]string{s.Target}, s.Files...)); err != nil {
		return out, err
	}
	fullConfig, err := wrapper(full, full, s.Target, name)
	if err != nil {
		return out, err
	}
	defer os.Remove(fullConfig)
	copyConfig, err := wrapper(full, root, s.Target, name)
	if err != nil {
		return out, err
	}
	if err := link(full, root); err != nil {
		return out, err
	}
	wantFiles, wantDiags, err := build(ctx, c, full, full, fullConfig)
	if err != nil {
		return out, err
	}
	gotFiles, gotDiags, err := build(ctx, c, full, root, copyConfig)
	if err != nil {
		return out, err
	}
	if !slices.Contains(wantFiles, s.Target) {
		return out, errors.New("the full tree build does not list the target")
	}
	out.MissingFiles, out.ExtraFiles = minus(wantFiles, gotFiles), minus(gotFiles, wantFiles)
	out.SameFiles = len(out.MissingFiles)+len(out.ExtraFiles) == 0
	out.Codes = append(minus(wantDiags, gotDiags), minus(gotDiags, wantDiags)...)
	out.SameDiagnostics = len(out.Codes) == 0
	if !out.Source {
		return out, nil
	}
	removed := sample(s.Sources, 1, func(p string) string { return s.Target + " " + p })[0]
	if err := os.Remove(filepath.Join(root, removed)); err != nil {
		return out, err
	}
	files, diags, err := build(ctx, c, full, root, copyConfig)
	if err != nil {
		return out, err
	}
	out.Detected = len(files) < len(gotFiles) || len(minus(diags, gotDiags)) > 0
	return out, nil
}

// compiles is the gate: the pinned project of the full tree has no diagnostic.
// A subject with no project compiles the script files under its prefixes.
func compiles(ctx context.Context, c tsc, full string, s subject) (int, []string, error) {
	options := map[string]any{"noEmit": true, "ignoreDeprecations": "6.0"}
	config := map[string]any{"compilerOptions": options}
	dir := "."
	if s.Project != "" {
		dir = path.Dir(s.Project)
		config["extends"] = "./" + path.Base(s.Project)
	} else {
		options["allowJs"], options["module"], options["moduleResolution"], options["types"] = true, "nodenext", "nodenext", []string{}
		include := []string{}
		for _, p := range s.Prefixes {
			for _, ext := range []string{"js", "jsx", "mjs", "cjs"} {
				include = append(include, p+"**/*."+ext)
			}
		}
		config["include"] = include
	}
	file := filepath.Join(full, dir, "tsconfig.lp266b-gate.json")
	if err := writeJSON(file, config); err != nil {
		return 0, nil, err
	}
	defer os.Remove(file)
	output, code, err := c.run(ctx, full, "-p", file)
	if err != nil {
		return 0, nil, err
	}
	found := diagnostics(output, full, full)
	codes := []string{}
	for _, d := range found {
		codes = append(codes, strings.Fields(d)[0])
	}
	slices.Sort(codes)
	if code != 0 && len(found) == 0 {
		return 0, nil, errors.New("the compiler failed with no diagnostic")
	}
	return len(found), slices.Compact(codes), nil
}

type gate struct {
	Diagnostics int      `json:"diagnostics"`
	Codes       []string `json:"codes"`
}

// tally is the counts of one group of cases.
type tally struct {
	Built           int `json:"built"`
	WithSource      int `json:"withSource"`
	SameFiles       int `json:"sameFiles"`
	SameDiagnostics int `json:"sameDiagnostics"`
	Detected        int `json:"detected"`
	Errors          int `json:"errors"`
}

func (t *tally) add(o outcome) {
	if o.Error != "" {
		t.Errors++
		return
	}
	t.Built++
	if o.SameFiles {
		t.SameFiles++
	}
	if o.SameDiagnostics {
		t.SameDiagnostics++
	}
	if o.Source {
		t.WithSource++
	}
	if o.Detected {
		t.Detected++
	}
}

type result struct {
	Subject    string         `json:"subject"`
	Gate       gate           `json:"gate"`
	Targets    map[string]int `json:"targets"`
	Complete   map[string]int `json:"complete"`
	WithSource map[string]int `json:"completeWithSource"`
	Stoppers   map[string]int `json:"stoppers"`
	// Counts are by target language, and only for subjects that compile.
	Counts map[string]*tally `json:"counts"`
	Digest string            `json:"digest"`
}

// verdict applies the bar of the row to the subjects that compile.
func verdict(results []result) (string, []string) {
	var all tally
	source := map[string]int{}
	subjects := 0
	for _, r := range results {
		used := false
		for lang, c := range r.Counts {
			all.Built += c.Built
			all.WithSource += c.WithSource
			all.SameFiles += c.SameFiles
			all.SameDiagnostics += c.SameDiagnostics
			all.Detected += c.Detected
			all.Errors += c.Errors
			source[lang] += c.WithSource
			used = used || c.WithSource > 0
		}
		if used {
			subjects++
		}
	}
	causes := []string{}
	need := func(ok bool, format string, args ...any) {
		if !ok {
			causes = append(causes, fmt.Sprintf(format, args...))
		}
	}
	need(all.WithSource >= 60, "%d targets with a source file, wanted 60", all.WithSource)
	need(subjects >= 2, "%d subjects, wanted 2", subjects)
	need(source["typescript"] >= 20, "%d TypeScript targets with a source file, wanted 20", source["typescript"])
	need(source["javascript"] >= 20, "%d JavaScript targets with a source file, wanted 20", source["javascript"])
	need(all.SameFiles == all.Built, "%d of %d copies list other tree files", all.Built-all.SameFiles, all.Built)
	need(all.SameDiagnostics == all.Built, "%d of %d copies have other diagnostics", all.Built-all.SameDiagnostics, all.Built)
	need(all.Errors == 0, "%d cases were not read", all.Errors)
	need(all.WithSource > 0 && all.Detected*100 >= all.WithSource*95, "the control was detected in %d of %d copies, wanted 0.95", all.Detected, all.WithSource)
	if len(causes) > 0 {
		return "FAIL", causes
	}
	return "PASS", causes
}

func run(ctx context.Context, phase, work string) error {
	var p pins
	if err := readJSON("pins.json", &p); err != nil {
		return err
	}
	work, err := filepath.Abs(work)
	if err != nil {
		return err
	}
	if work, err = filepath.EvalSymlinks(work); err != nil {
		return err
	}
	for _, dir := range []string{"sets", "gate", "cases", "scratch"} {
		if err := os.MkdirAll(filepath.Join(work, dir), 0o700); err != nil {
			return err
		}
	}
	switch phase {
	case "sets":
		for _, s := range current(p) {
			got, err := needed(ctx, filepath.Join(work, "subjects", s.Name), s)
			if err != nil {
				return fmt.Errorf("%s: %w", s.Name, err)
			}
			if err := writeJSON(filepath.Join(work, "sets", s.Name+".json"), got); err != nil {
				return err
			}
			fmt.Println(s.Name, "targets", got.Targets, "complete", got.Complete, "with source", got.WithSource)
		}
		return nil
	case "gate":
		c, err := newTSC(work)
		if err != nil {
			return err
		}
		for _, s := range current(p) {
			n, codes, err := compiles(ctx, c, filepath.Join(work, "installed", s.Name), s)
			if err != nil {
				return fmt.Errorf("%s: %w", s.Name, err)
			}
			if err := writeJSON(filepath.Join(work, "gate", s.Name+".json"), gate{n, codes}); err != nil {
				return err
			}
			fmt.Println(s.Name, n, codes)
		}
		return nil
	case "grade":
		return grade(ctx, work, p)
	case "report":
		return report(work, p)
	}
	return errors.New("want sets, gate, grade or report")
}

func cases(work string, p pins, s subject) ([]set, gate, subjectSets, error) {
	var g gate
	var sets subjectSets
	if err := readJSON(filepath.Join(work, "gate", s.Name+".json"), &g); err != nil {
		return nil, g, sets, err
	}
	if err := readJSON(filepath.Join(work, "sets", s.Name+".json"), &sets); err != nil {
		return nil, g, sets, err
	}
	// A subject that does not compile is left out, so it is not built.
	if g.Diagnostics > 0 {
		return nil, g, sets, nil
	}
	var with, without []set
	for _, one := range sets.Sets {
		if len(one.Sources) > 0 {
			with = append(with, one)
		} else {
			without = append(without, one)
		}
	}
	name := func(s set) string { return s.Target }
	return append(sample(with, p.WithSourceCap, name), sample(without, p.SourcelessCap, name)...), g, sets, nil
}

func caseFile(work, subject, target string) string {
	return filepath.Join(work, "cases", subject+"-"+digest(target)[:16]+".json")
}

// grade reads the sampled cases with two workers. A saved case is not read
// again, and FATHOM_LP266B_LIMIT ends a trial after that many cases.
func grade(ctx context.Context, work string, p pins) error {
	c, err := newTSC(work)
	if err != nil {
		return err
	}
	type job struct {
		subject string
		set     set
	}
	jobs := []job{}
	for _, s := range current(p) {
		list, _, _, err := cases(work, p, s)
		if err != nil {
			return err
		}
		for _, one := range list {
			if _, err := os.Stat(caseFile(work, s.Name, one.Target)); err != nil {
				jobs = append(jobs, job{s.Name, one})
			}
		}
	}
	var limit int
	if _, err := fmt.Sscan(os.Getenv("FATHOM_LP266B_LIMIT"), &limit); err == nil {
		jobs = jobs[:min(limit, len(jobs))]
	}
	fmt.Println("cases to read", len(jobs))
	// The workers write differently named wrappers, so they may share a
	// full tree.
	queue := make(chan job)
	var wait sync.WaitGroup
	failed := make([]error, workers)
	for w := range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for j := range queue {
				full := filepath.Join(work, "installed", j.subject)
				out, err := readCase(ctx, c, full, filepath.Join(work, "scratch"), j.set, w)
				if err != nil {
					out.Error = strings.ReplaceAll(err.Error(), work, "")
				}
				out.Subject = j.subject
				if err := writeJSON(caseFile(work, j.subject, j.set.Target), out); err != nil {
					failed[w] = err
				}
			}
		}()
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	wait.Wait()
	return errors.Join(failed...)
}

func report(work string, p pins) error {
	var stored []result
	if err := readJSON("results.json", &stored); err != nil {
		return err
	}
	// Rounds are pinned in order, so the stored results come first.
	results, err := earlier(p, stored)
	if err != nil {
		return err
	}
	for _, s := range current(p) {
		list, g, sets, err := cases(work, p, s)
		if err != nil {
			return err
		}
		r := result{Subject: s.Name, Gate: g, Targets: sets.Targets, Complete: sets.Complete, WithSource: sets.WithSource, Stoppers: sets.Stoppers, Counts: map[string]*tally{}}
		var lines strings.Builder
		for _, one := range list {
			var o outcome
			if err := readJSON(caseFile(work, s.Name, one.Target), &o); err != nil {
				return err
			}
			if r.Counts[o.Language] == nil {
				r.Counts[o.Language] = &tally{}
			}
			r.Counts[o.Language].add(o)
			fmt.Fprintln(&lines, o.Target, o.SameFiles, o.SameDiagnostics, o.Detected, o.Error != "")
		}
		r.Digest = digest(lines.String())
		results = append(results, r)
	}
	if err := writeJSON("results.json", results); err != nil {
		return err
	}
	v, causes := verdict(results)
	fmt.Println(v, causes)
	return nil
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: lp2-66b sets|gate|grade|report WORK")
		os.Exit(2)
	}
	if err := run(context.Background(), os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
