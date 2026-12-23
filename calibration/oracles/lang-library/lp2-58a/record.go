//go:build ignore

// Record compares fathom-lang pack with aider's repository map on recorded
// commits. -checkouts holds one full Git clone per subject in subjects.json,
// named for the subject. The program checks out and cleans them, so give it
// clones of its own. record.json holds names, counts and digests only.
//
//	go run record.go -checkouts DIR -pack FATHOM_LANG -python PYTHON
//
// PYTHON is the environment aider_map.py names. Each subject is checkpointed in
// DIR after every commit, so a stopped run goes on where it was. -only measures
// one subject, to run the subjects side by side. A last run without -only
// writes record.json. Remove the checkpoints after a change to the pack.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

const perSubject = 50

var budgets = []int{8 << 10, 32 << 10}

type subject struct{ Subject, Repository, Revision string }

type budgetResult struct {
	Pack      int    `json:"pack"`
	Aider     int    `json:"aider"`
	PackBytes int    `json:"pack_bytes"`
	MapBytes  int    `json:"map_bytes"`
	MapDigest string `json:"map_sha256"`
}

type commitResult struct {
	Subject string `json:"subject"`
	Commit  string `json:"commit"`
	Needed  int    `json:"needed"`
	// InGiven is the needed declarations in the changed files, which aider's
	// map leaves out because it holds those files as given.
	InGiven int            `json:"needed_in_given_files"`
	Budgets []budgetResult `json:"budgets"`
}

type mean struct {
	Budget int     `json:"budget"`
	Pack   float64 `json:"pack"`
	Aider  float64 `json:"aider"`
	// AiderGiven also credits aider with every declaration in a given file,
	// at no cost in bytes.
	AiderGiven float64 `json:"aider_with_given_files"`
}

// encode writes a row per line, its fields in the order "columns" names them.
func encode(r *record) []byte {
	line := func(v any) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			log.Fatal(err)
		}
		return data
	}
	var out bytes.Buffer
	head := *r
	head.Rows = nil
	fmt.Fprintf(&out, "{\n\"summary\": %s,\n", line(head))
	fmt.Fprintf(&out, "\"columns\": [\"subject\",\"commit\",\"needed\",\"needed_in_given_files\",\"per budget: pack,aider,pack_bytes,map_bytes,map_sha256\"],\n\"rows\": [\n")
	for i, row := range r.Rows {
		fields := []any{row.Subject, row.Commit, row.Needed, row.InGiven}
		for _, b := range row.Budgets {
			fields = append(fields, []any{b.Pack, b.Aider, b.PackBytes, b.MapBytes, b.MapDigest})
		}
		out.Write(line(fields))
		if i < len(r.Rows)-1 {
			out.WriteByte(',')
		}
		out.WriteByte('\n')
	}
	out.WriteString("]\n}\n")
	return out.Bytes()
}

// checkpoint is one subject's progress. Last is the last commit finished.
type checkpoint struct {
	Last   string `json:"last"`
	Record record `json:"record"`
}

type record struct {
	Aider      string         `json:"aider"`
	Commits    int            `json:"commits"`
	OverBudget int            `json:"over_budget"`
	Unequal    int            `json:"reruns_unequal"`
	Skipped    map[string]int `json:"skipped"`
	Means      []mean         `json:"means"`
	Rows       []commitResult `json:"rows,omitempty"`
}

type decl struct {
	file string
	line int
}

func git(dir string, args ...string) []byte {
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.autocrlf=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.Output()
	if err != nil {
		log.Fatalf("git %v: %v", args, err)
	}
	return out
}

// changed reads the new-side lines of a diff without context.
func changed(diff []byte) map[string][][2]int {
	out := map[string][][2]int{}
	name := ""
	for _, line := range strings.Split(string(diff), "\n") {
		if rest, ok := strings.CutPrefix(line, "+++ "); ok {
			name, _ = strings.CutPrefix(rest, "b/")
			continue
		}
		if !strings.HasPrefix(line, "@@ ") || name == "/dev/null" {
			continue
		}
		start, count, has := strings.Cut(strings.TrimPrefix(strings.Fields(line)[2], "+"), ",")
		from, _ := strconv.Atoi(start)
		n := 1
		if has {
			n, _ = strconv.Atoi(count)
		}
		if n == 0 {
			// A removal changes the declaration that holds both lines around it.
			out[name] = append(out[name], [2]int{from + 1, -from})
			continue
		}
		out[name] = append(out[name], [2]int{from, from + n - 1})
	}
	return out
}

type parsed struct {
	fset *token.FileSet
	file *ast.File
	src  []string
}

var cache = map[string]*parsed{}

func parse(name string) *parsed {
	if p, ok := cache[name]; ok {
		return p
	}
	src, err := os.ReadFile(name)
	if err != nil {
		log.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		cache[name] = nil
		return nil
	}
	cache[name] = &parsed{fset, f, strings.Split(string(src), "\n")}
	return cache[name]
}

// units lists the top-level declarations of a file, a spec of a grouped one.
func (p *parsed) units() (out []ast.Node) {
	for _, d := range p.file.Decls {
		g, ok := d.(*ast.GenDecl)
		switch {
		case !ok:
			out = append(out, d)
		case g.Tok != token.IMPORT:
			for _, s := range g.Specs {
				out = append(out, s)
			}
		}
	}
	return out
}

func (p *parsed) span(n ast.Node) (int, int) {
	return p.fset.PositionFor(n.Pos(), false).Line, p.fset.PositionFor(n.End()-1, false).Line
}

func (p *parsed) nameLine(n ast.Node) int {
	pos := n.Pos()
	switch d := n.(type) {
	case *ast.FuncDecl:
		pos = d.Name.Pos()
	case *ast.TypeSpec:
		pos = d.Name.Pos()
	case *ast.ValueSpec:
		pos = d.Names[0].Pos()
	}
	return p.fset.PositionFor(pos, false).Line
}

// needed is the in-tree declarations go/types resolves from the changed ones
// that lie outside them.
func needed(root string, lines map[string][][2]int) ([]decl, string) {
	dirs := map[string]bool{}
	for name := range lines {
		dirs["./"+filepath.ToSlash(filepath.Dir(name))] = true
	}
	var patterns []string
	for d := range dirs {
		patterns = append(patterns, d)
	}
	slices.Sort(patterns)
	pkgs, err := packages.Load(&packages.Config{
		Dir: root, Env: append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod"),
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports,
	}, patterns...)
	if err != nil {
		return nil, "load"
	}
	out := map[decl]bool{}
	held := map[decl]bool{}
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, "type-errors"
		}
		for i, f := range pkg.Syntax {
			rel, err := filepath.Rel(root, pkg.CompiledGoFiles[i])
			if err != nil {
				continue
			}
			ranges := lines[filepath.ToSlash(rel)]
			if len(ranges) == 0 {
				continue
			}
			here := parsed{fset: pkg.Fset, file: f}
			for _, unit := range here.units() {
				from, to := here.span(unit)
				if !slices.ContainsFunc(ranges, func(r [2]int) bool {
					if r[1] < 0 {
						return from < r[0] && to >= r[0]
					}
					return from <= r[1] && to >= r[0]
				}) {
					continue
				}
				held[decl{filepath.ToSlash(rel), here.nameLine(unit)}] = true
				ast.Inspect(unit, func(n ast.Node) bool {
					id, ok := n.(*ast.Ident)
					if !ok {
						return true
					}
					obj := pkg.TypesInfo.Uses[id]
					if _, isImport := obj.(*types.PkgName); isImport || obj == nil || obj.Pkg() == nil || !obj.Pos().IsValid() {
						return true
					}
					at := pkg.Fset.PositionFor(obj.Pos(), false)
					name, err := filepath.Rel(root, at.Filename)
					if err != nil || strings.HasPrefix(name, "..") || !strings.HasSuffix(name, ".go") {
						return true
					}
					target := parse(at.Filename)
					if target == nil {
						return true
					}
					for _, u := range target.units() {
						if a, b := target.span(u); at.Line >= a && at.Line <= b {
							out[decl{filepath.ToSlash(name), target.nameLine(u)}] = true
						}
					}
					return true
				})
			}
		}
	}
	var list []decl
	for d := range out {
		if !held[d] {
			list = append(list, d)
		}
	}
	return list, ""
}

// pack runs the verb twice and returns its bytes and the spans it holds.
func pack(binary, root, diff string, budget int, r *record) (int, func(decl) bool) {
	var first []byte
	var failure bytes.Buffer
	for range 2 {
		cmd := exec.Command(binary, "pack", "-root", root, "-budget", strconv.Itoa(budget), "-diff", diff)
		cmd.Stderr = &failure
		out, _ := cmd.Output()
		if first == nil {
			first = out
		} else if !bytes.Equal(first, out) {
			r.Unequal++
			log.Printf("unequal reruns at budget %d in %s", budget, root)
		}
	}
	type row struct {
		Row, Path string
		Bytes     int
		Used      int
		Range     struct {
			Line    int `json:"line"`
			EndLine int `json:"end_line"`
		}
	}
	var spans []row
	total, summary := 0, false
	dec := json.NewDecoder(bytes.NewReader(first))
	for {
		var next row
		if err := dec.Decode(&next); err == io.EOF {
			break
		} else if err != nil {
			log.Fatal(err)
		}
		switch next.Row {
		case "span":
			spans, total = append(spans, next), total+next.Bytes
		case "summary":
			summary = true
		}
	}
	if !summary {
		// Never a skip: a deadline on a busy machine would change the sample.
		log.Fatalf("pack gave no summary: %s", failure.String())
	}
	if total > budget {
		r.OverBudget++
	}
	return total, func(d decl) bool {
		return slices.ContainsFunc(spans, func(s row) bool {
			return s.Path == d.file && s.Range.Line <= d.line && s.Range.EndLine >= d.line
		})
	}
}

// shown reports whether aider's map prints the line that names a declaration.
func shown(text, root string, d decl) bool {
	p := parse(filepath.Join(root, d.file))
	want := strings.TrimSpace(p.src[d.line-1])
	file := ""
	for _, line := range strings.Split(text, "\n") {
		body, ok := strings.CutPrefix(line, "│")
		switch {
		case ok:
			got := strings.TrimSpace(body)
			if file == d.file && got != "" && (got == want || len(body) >= 100 && strings.HasPrefix(want, got)) {
				return true
			}
		case strings.HasSuffix(line, ":"):
			file = strings.TrimSuffix(line, ":")
		}
	}
	return false
}

func main() {
	log.SetFlags(0)
	checkouts := flag.String("checkouts", "", "")
	binary := flag.String("pack", "", "")
	python := flag.String("python", "python3", "")
	only := flag.String("only", "", "")
	flag.Parse()
	data, err := os.ReadFile("subjects.json")
	if err != nil {
		log.Fatal(err)
	}
	var subjects []subject
	if err := json.Unmarshal(data, &subjects); err != nil {
		log.Fatal(err)
	}
	server := exec.Command(*python, "-I", "aider_map.py")
	in, _ := server.StdinPipe()
	out, _ := server.StdoutPipe()
	server.Stderr = os.Stderr
	if err := server.Start(); err != nil {
		log.Fatal(err)
	}
	answers := bufio.NewReader(out)
	total := &record{Aider: "aider-chat 0.86.2, scipy 1.18.1", Skipped: map[string]int{}}
	for _, s := range subjects {
		if *only != "" && *only != s.Subject {
			continue
		}
		diffFile := filepath.Join(*checkouts, s.Subject+".patch")
		saved := filepath.Join(*checkouts, s.Subject+".json")
		state := checkpoint{}
		if data, err := os.ReadFile(saved); err == nil {
			if err := json.Unmarshal(data, &state); err != nil {
				log.Fatal(err)
			}
		}
		r := &state.Record
		if r.Skipped == nil {
			r.Skipped = map[string]int{}
		}
		root, err := filepath.Abs(filepath.Join(*checkouts, s.Subject))
		if err != nil {
			log.Fatal(err)
		}
		if root, err = filepath.EvalSymlinks(root); err != nil {
			log.Fatal(err)
		}
		commits := strings.Fields(string(git(root, "rev-list", "--no-merges", s.Revision)))
		if state.Last != "" {
			commits = commits[slices.Index(commits, state.Last)+1:]
		}
		finished := func(commit string) {
			state.Last = commit
			data, err := json.Marshal(state)
			if err != nil {
				log.Fatal(err)
			}
			if err := os.WriteFile(saved, data, 0o600); err != nil {
				log.Fatal(err)
			}
		}
		for _, commit := range commits {
			if len(r.Rows) == perSubject {
				break
			}
			args := []string{"diff", "--no-renames", "--no-ext-diff", commit + "^", commit, "--", "*.go", ":(exclude)*_test.go", ":(exclude)vendor"}
			if len(bytes.Fields(git(root, "rev-list", "--parents", "-n1", commit))) != 2 {
				continue
			}
			lines := changed(git(root, append([]string{"diff", "-U0"}, args[1:]...)...))
			if len(lines) == 0 {
				r.Skipped["no-go-change"]++
				finished(commit)
				continue
			}
			git(root, "checkout", "-q", "-f", commit)
			git(root, "clean", "-q", "-f", "-d", "-x", "-e", ".aider*")
			clear(cache)
			want, reason := needed(root, lines)
			git(root, "checkout", "-q", "-f", "--", ".")
			if reason == "" && len(want) < 3 {
				reason = "fewer-than-3-needed"
			}
			if reason != "" {
				r.Skipped[reason]++
				finished(commit)
				continue
			}
			if err := os.WriteFile(diffFile, git(root, args...), 0o600); err != nil {
				log.Fatal(err)
			}
			var chat, other []string
			for _, name := range strings.Split(strings.TrimRight(string(git(root, "ls-files", "-z")), "\x00"), "\x00") {
				if info, err := os.Lstat(filepath.Join(root, name)); err != nil || !info.Mode().IsRegular() {
					continue
				}
				if _, ok := lines[name]; ok {
					chat = append(chat, name)
				} else {
					other = append(other, name)
				}
			}
			slices.Sort(chat)
			request, _ := json.Marshal(map[string]any{"root": root, "chat": chat, "other": other, "budgets": budgets})
			fmt.Fprintf(in, "%s\n", request)
			answer, err := answers.ReadBytes('\n')
			if err != nil {
				log.Fatal(err)
			}
			var maps []string
			if err := json.Unmarshal(answer, &maps); err != nil {
				log.Fatal(err)
			}
			row := commitResult{Subject: s.Subject, Commit: commit, Needed: len(want)}
			for _, d := range want {
				if _, given := lines[d.file]; given {
					row.InGiven++
				}
			}
			for i, budget := range budgets {
				used, holds := pack(*binary, root, diffFile, budget, r)
				sum := sha256.Sum256([]byte(maps[i]))
				result := budgetResult{PackBytes: used, MapBytes: len(maps[i]), MapDigest: hex.EncodeToString(sum[:])}
				for _, d := range want {
					if holds(d) {
						result.Pack++
					}
					if shown(maps[i], root, d) {
						result.Aider++
					}
				}
				row.Budgets = append(row.Budgets, result)
			}
			r.Rows = append(r.Rows, row)
			finished(commit)
			log.Printf("%s %d %s needed %d", s.Subject, len(r.Rows), commit[:9], row.Needed)
		}
		total.Rows = append(total.Rows, r.Rows...)
		total.OverBudget += r.OverBudget
		total.Unequal += r.Unequal
		for reason, n := range r.Skipped {
			total.Skipped[reason] += n
		}
	}
	if *only != "" {
		return
	}
	r := total
	r.Commits = len(r.Rows)
	for i, budget := range budgets {
		m := mean{Budget: budget}
		for _, row := range r.Rows {
			m.Pack += float64(row.Budgets[i].Pack) / float64(row.Needed) / float64(r.Commits)
			m.Aider += float64(row.Budgets[i].Aider) / float64(row.Needed) / float64(r.Commits)
			m.AiderGiven += float64(row.Budgets[i].Aider+row.InGiven) / float64(row.Needed) / float64(r.Commits)
		}
		r.Means = append(r.Means, m)
	}
	if err := os.WriteFile("record.json", encode(r), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("commits %d over %d unequal %d skipped %v means %+v", r.Commits, r.OverBudget, r.Unequal, r.Skipped, r.Means)
}
