// Command lp2-45d reads same-body renames on real history. The native step
// recounts candidates with go/ast and CPython and reads no fathom output. The
// record step runs a fathom-lang binary on the same commits.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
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
)

// maxCommits bounds the first-parent commits read per subject, newest first.
const maxCommits = 3000

type subject struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	URL      string `json:"url"`
	Commit   string `json:"commit"`
}

// candidate is one native rename candidate.
type candidate struct {
	Subject string `json:"subject"`
	Commit  string `json:"commit"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	From    string `json:"from"`
	To      string `json:"to"`
	Lines   [4]int `json:"lines"`
	Tokens  int    `json:"tokens"`
}

// pair is one rename fathom named.
type pair struct {
	Subject string `json:"subject"`
	Commit  string `json:"commit"`
	Path    string `json:"path"`
	From    string `json:"from"`
	To      string `json:"to"`
}

type candidates struct {
	Commits    map[string]int `json:"commits"`
	Candidates []candidate    `json:"candidates"`
}

func git(dir string, args ...string) ([]byte, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return nil, fmt.Errorf("git %v: %w", args, err)
	}
	return out, nil
}

func commits(dir, pin string) ([]string, error) {
	out, err := git(dir, "rev-list", "--first-parent", "--min-parents=1", "-n", strconv.Itoa(maxCommits), pin)
	return strings.Fields(string(out)), err
}

type goDecl struct {
	name, kind, key string
	line, end, size int
}

func goTokens(src []byte) (string, int) {
	var lex scanner.Scanner
	lex.Init(token.NewFileSet().AddFile("", -1, len(src)), src, nil, 0)
	var out strings.Builder
	n := 0
	for {
		_, tok, lit := lex.Scan()
		if tok == token.EOF {
			return out.String(), n
		}
		if tok != token.SEMICOLON {
			out.WriteString(tok.String() + strconv.Quote(lit))
			n++
		}
	}
}

func goDecls(src []byte) []goDecl {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "f.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	at := func(p token.Pos) int { return fset.PositionFor(p, false).Offset }
	line := func(p token.Pos) int { return fset.PositionFor(p, false).Line }
	var out []goDecl
	add := func(kind, owner string, name *ast.Ident, from, sigEnd, bodyFrom, end token.Pos, doc *ast.CommentGroup) {
		var directives string
		if doc != nil {
			for _, c := range doc.List {
				if strings.HasPrefix(c.Text, "//go:") {
					directives += c.Text
				}
			}
		}
		before, _ := goTokens(src[at(from):at(name.Pos())])
		after, _ := goTokens(src[at(name.End()):at(sigEnd)])
		body, n := goTokens(src[at(bodyFrom):at(end)])
		out = append(out, goDecl{owner + name.Name, kind, strings.Join([]string{kind, owner, file.Name.Name, directives, before, after, body}, "\x00"),
			line(from), line(end), n})
	}
	for _, top := range file.Decls {
		switch node := top.(type) {
		case *ast.FuncDecl:
			if node.Body == nil {
				continue
			}
			kind, owner := "func", ""
			if node.Recv != nil && len(node.Recv.List) > 0 {
				recv := types.ExprString(node.Recv.List[0].Type)
				recv, _, _ = strings.Cut(strings.TrimPrefix(recv, "*"), "[")
				kind, owner = "method", recv+"."
			}
			add(kind, owner, node.Name, node.Pos(), node.Type.End(), node.Body.Pos(), node.End(), node.Doc)
		case *ast.GenDecl:
			for _, spec := range node.Specs {
				if s, ok := spec.(*ast.TypeSpec); ok {
					add("type", "", s.Name, s.Pos(), s.Type.Pos(), s.Type.Pos(), s.Type.End(), s.Doc)
				}
			}
		}
	}
	return out
}

func goCandidates(old, new []byte) []candidate {
	before, after := goDecls(old), goDecls(new)
	named := func(side []goDecl, name string) bool {
		return slices.ContainsFunc(side, func(d goDecl) bool { return d.name == name })
	}
	var out []candidate
	for _, d := range before {
		if named(after, d.name) {
			continue
		}
		for _, to := range after {
			if to.key == d.key && !named(before, to.name) {
				out = append(out, candidate{Kind: d.kind, From: d.name, To: to.name, Lines: [4]int{d.line, d.end, to.line, to.end}, Tokens: d.size})
			}
		}
	}
	return out
}

type python struct {
	in  io.WriteCloser
	out *bufio.Reader
}

func startPython(interpreter string) (*python, error) {
	cmd := exec.Command(interpreter, "-I", "recount.py")
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	return &python{in, bufio.NewReader(out)}, cmd.Start()
}

func (p *python) candidates(old, new []byte) ([]candidate, error) {
	line, err := json.Marshal(map[string]string{"old": string(old), "new": string(new)})
	if err != nil {
		return nil, err
	}
	if _, err := p.in.Write(append(line, '\n')); err != nil {
		return nil, err
	}
	answer, err := p.out.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var rows [][]any
	if err := json.Unmarshal(answer, &rows); err != nil {
		return nil, err
	}
	num := func(v any) int { return int(v.(float64)) }
	var out []candidate
	for _, r := range rows {
		out = append(out, candidate{Kind: r[0].(string), From: r[1].(string), To: r[2].(string),
			Lines: [4]int{num(r[3]), num(r[4]), num(r[5]), num(r[6])}, Tokens: num(r[7])})
	}
	return out, nil
}

// native recounts the candidates of every modified file of every listed commit.
func native(subjects []subject, clones, interpreter string) (*candidates, error) {
	py, err := startPython(interpreter)
	if err != nil {
		return nil, err
	}
	out := &candidates{Commits: map[string]int{}}
	for _, s := range subjects {
		dir := filepath.Join(clones, s.Name)
		list, err := commits(dir, s.Commit)
		if err != nil {
			return nil, err
		}
		out.Commits[s.Name] = len(list)
		ext := map[string]string{"go": ".go", "python": ".py"}[s.Language]
		found := len(out.Candidates)
		for _, c := range list {
			listing, err := git(dir, "diff-tree", "-r", "-z", "--no-renames", "--diff-filter=M", c+"^1", c)
			if err != nil {
				return nil, err
			}
			fields := strings.Split(string(listing), "\x00")
			for i := 0; i+1 < len(fields); i += 2 {
				path := fields[i+1]
				if !strings.HasSuffix(path, ext) {
					continue
				}
				old, err := git(dir, "show", c+"^1:"+path)
				if err != nil {
					return nil, err
				}
				new, err := git(dir, "show", c+":"+path)
				if err != nil {
					return nil, err
				}
				var rows []candidate
				if s.Language == "go" {
					rows = goCandidates(old, new)
				} else if rows, err = py.candidates(old, new); err != nil {
					return nil, err
				}
				for _, row := range rows {
					row.Subject, row.Commit, row.Path = s.Name, c, path
					out.Candidates = append(out.Candidates, row)
				}
			}
		}
		log.Printf("%s: %d commits, %d candidates", s.Name, len(list), len(out.Candidates)-found)
	}
	return out, nil
}

// trace asks the binary for the renames of one commit.
func trace(bin, clone, commit string) ([]pair, error) {
	// -git takes object names, not revision expressions.
	parent, err := git(clone, "rev-parse", commit+"^1")
	if err != nil {
		return nil, err
	}
	data, err := exec.Command(bin, "treedelta", "-symbols", "-git", clone, strings.TrimSpace(string(parent)), commit).Output()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return nil, err
	}
	type position struct {
		Identity struct {
			Name string `json:"name"`
		} `json:"identity"`
		Path string `json:"path"`
	}
	var report struct {
		Symbols *struct {
			Renamed []struct{ From, To position }
			Unread  []struct{ Path, Reason string }
		} `json:"symbols"`
	}
	if err := json.Unmarshal(data, &report); err != nil || report.Symbols == nil || report.Symbols.Renamed == nil {
		return nil, fmt.Errorf("treedelta gave no renames for %s: %v", commit, err)
	}
	for _, u := range report.Symbols.Unread {
		if u.Path == "." {
			return nil, fmt.Errorf("treedelta refused a side of %s: %s", commit, u.Reason)
		}
	}
	out := []pair{}
	for _, m := range report.Symbols.Renamed {
		out = append(out, pair{Commit: commit, Path: m.From.Path, From: m.From.Identity.Name, To: m.To.Identity.Name})
	}
	return out, nil
}

// record runs the binary on the commits named in only, one "subject commit" per
// line. It saves each commit, so a second start goes on from there.
func record(bin, clones, only string) ([]pair, error) {
	list, err := os.ReadFile(only)
	if err != nil {
		return nil, err
	}
	saved := filepath.Join(clones, "lp2-45d-read")
	if err := os.MkdirAll(saved, 0o755); err != nil {
		return nil, err
	}
	out := []pair{}
	lines := strings.Split(strings.TrimSpace(string(list)), "\n")
	for i, line := range lines {
		name, commit, _ := strings.Cut(line, " ")
		file := filepath.Join(saved, commit+".json")
		var rows []pair
		if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &rows) != nil {
			if rows, err = trace(bin, filepath.Join(clones, name), commit); err != nil {
				return nil, err
			}
			data, err := json.Marshal(rows)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(file, data, 0o644); err != nil {
				return nil, err
			}
		}
		for _, row := range rows {
			row.Subject = name
			out = append(out, row)
		}
		if i%100 == 99 {
			log.Printf("%d of %d commits", i+1, len(lines))
		}
	}
	return out, nil
}

func pack(name string, v any) error {
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	enc := json.NewEncoder(z)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	return os.WriteFile(name, out.Bytes(), 0o644)
}

func main() {
	clones := flag.String("clones", "", "folder holding one clone per subject, outside this repository")
	interpreter := flag.String("python", "python3", "CPython that reads the Python subjects")
	bin := flag.String("fathom", "", "fathom-lang binary (record only)")
	only := flag.String("commits", "", "file of 'subject commit' lines (sweep writes it, record reads it)")
	flag.Parse()
	var subjects []subject
	data, err := os.ReadFile("subjects.json")
	if err == nil {
		err = json.Unmarshal(data, &subjects)
	}
	if err != nil {
		log.Fatal(err)
	}
	switch flag.Arg(0) {
	case "native":
		var out *candidates
		if out, err = native(subjects, *clones, *interpreter); err == nil {
			err = pack("candidates.json.gz", out)
		}
	case "sweep":
		var out []string
		if out, err = sweep(subjects, *clones); err == nil {
			err = os.WriteFile(*only, []byte(strings.Join(out, "\n")+"\n"), 0o644)
		}
	case "record":
		var out []pair
		if out, err = record(*bin, *clones, *only); err == nil {
			err = pack("record.json.gz", out)
		}
	default:
		err = errors.New("want native, sweep or record")
	}
	if err != nil {
		log.Fatal(err)
	}
}
