package view_test

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const mentionOracle = "../../../calibration/oracles/lang-library/lp2-47e/"

// renamePair is one line of LANGUAGE.jsonl, which renames.py wrote: a repository when Commit is empty, else a code
// span at the parent commit and the symbol universal-ctags says the commit renamed.
type renamePair struct {
	Repository, Head, Commit, Parent, Path, Name string
	Commits, Line, Col                           int
	Symbol                                       struct {
		Path, Kind string
		Line       int
	}
}

// renameGrade is one line of LANGUAGE.grades.jsonl, in the order of the pairs. Hit says whether the renamed symbol
// is a candidate.
type renameGrade struct {
	Candidates int    `json:"candidates"`
	Hit        bool   `json:"hit"`
	Reason     string `json:"reason,omitempty"`
}

func readJSONLines[T any](t *testing.T, name string) []T {
	t.Helper()
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var out []T
	for lines := bufio.NewScanner(file); lines.Scan(); {
		var row T
		if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	return out
}

// renameFixture is one hand-written rename. The parent tree holds Old, and the commit writes New in its place.
// Want is the grade of the pair at the parent. Pair.Line and Pair.Col locate the span in doc.md.
type renameFixture struct {
	Files    map[string]string
	Old, New string
	Pair     renamePair
	Want     renameGrade
}

func fixturePair(line, col int, symbolPath string, symbolLine int) renamePair {
	p := renamePair{Path: "doc.md", Line: line, Col: col}
	p.Symbol.Path, p.Symbol.Line = symbolPath, symbolLine
	return p
}

var renameFixtures = map[string][]renameFixture{
	"Go": {
		{map[string]string{"a/a.go": "package a\n\ntype T struct{}\n\nfunc (T) Load() {}\n", "doc.md": "Load it with\n`T.Load()`.\n"},
			"Load", "Fetch", fixturePair(2, 2, "a/a.go", 5), renameGrade{Candidates: 1, Hit: true}},
		{map[string]string{"a/a.go": "package a\n\nfunc Load() {}\n", "b/b.go": "package b\n\nfunc Load() {}\n", "doc.md": "Call `Load`.\n"},
			"Load", "Fetch", fixturePair(1, 7, "b/b.go", 3), renameGrade{Candidates: 2, Hit: true}},
	},
	"Python": {
		{map[string]string{"m.py": "class Store:\n    def load(self):\n        pass\n", "doc.md": "- `Store.load`\n"},
			"load", "fetch", fixturePair(1, 4, "m.py", 2), renameGrade{Candidates: 1, Hit: true}},
		{map[string]string{"m.py": "class Store:\n    pass\n", "n.py": "class Store:\n    pass\n", "doc.md": "`Store(1)`\n"},
			"Store", "Shelf", fixturePair(1, 2, "n.py", 1), renameGrade{Candidates: 2, Hit: true}},
	},
	"TypeScript": {
		{map[string]string{"s.ts": "export class Store {\n  load(): void {}\n}\n", "doc.md": "# `Store.load()`\n"},
			"load", "fetch", fixturePair(1, 4, "s.ts", 2), renameGrade{Candidates: 1, Hit: true}},
		{map[string]string{"s.ts": "export function load() {}\n", "t.ts": "export interface T {\n  load: number;\n}\n", "doc.md": "`load`\n"},
			"load", "fetch", fixturePair(1, 2, "s.ts", 1), renameGrade{Candidates: 2, Hit: true}},
	},
}

// checkRenameFixtures grades each hand-written rename with the grader the clones use. The committed document names
// the new symbol, and at the commit the old document names none.
func checkRenameFixtures(t *testing.T, language string) {
	for i, f := range renameFixtures[language] {
		grade := func(code, doc string) renameGrade {
			tree := map[string]string{}
			for name, src := range f.Files {
				to := code
				if name == f.Pair.Path {
					to = doc
				}
				tree[name] = strings.ReplaceAll(src, f.Old, to)
			}
			return gradeRename(f.Pair, view.ResolveMentions(context.Background(), mentionTree(tree), view.TreeOptions{}).Mentions)
		}
		if got := grade(f.Old, f.Old); got != f.Want {
			t.Errorf("fixture %d at the parent: %+v, want %+v", i, got, f.Want)
		}
		if got := grade(f.New, f.New); got != f.Want {
			t.Errorf("fixture %d at the commit: %+v, want %+v", i, got, f.Want)
		}
		if got := grade(f.New, f.Old); got != (renameGrade{Reason: view.MentionNoSymbol}) {
			t.Errorf("fixture %d with the document left behind: %+v", i, got)
		}
	}
	if len(renameFixtures[language]) == 0 {
		t.Error("no hand-written rename")
	}
}

// The hand-written renames are always resolved and graded. Then the bar of row LP2-47e over the committed pairs and grades. With FATHOM_LP247E set to a folder of bare clones
// named OWNER_NAME.git, every pair is graded again and must give the committed grade.
// FATHOM_LP247E_RECORD names a folder to write the new grades to instead.
func TestMentionsAgreeWithRenameHistory(t *testing.T) {
	for _, language := range []string{"Go", "Python", "TypeScript"} {
		t.Run(language, func(t *testing.T) {
			checkRenameFixtures(t, language)
			var pairs []renamePair
			pinned := map[string]bool{}
			for _, p := range readJSONLines[renamePair](t, mentionOracle+language+".jsonl") {
				if p.Commit == "" {
					pinned[p.Repository] = len(p.Head) == 40 && p.Commits > 0
					continue
				}
				if !pinned[p.Repository] || p.Symbol.Path == "" {
					t.Errorf("%s %s:%d has no pinned repository or no symbol", p.Commit, p.Path, p.Line)
				}
				pairs = append(pairs, p)
			}
			clones, record := os.Getenv("FATHOM_LP247E"), os.Getenv("FATHOM_LP247E_RECORD")
			var grades []renameGrade
			if clones != "" {
				grades = gradeRenames(t, clones, pairs)
			}
			if clones != "" && record != "" {
				var out bytes.Buffer
				for _, g := range grades {
					raw, _ := json.Marshal(g)
					out.Write(append(raw, '\n'))
				}
				if err := os.WriteFile(filepath.Join(record, language+".grades.jsonl"), out.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				committed := readJSONLines[renameGrade](t, mentionOracle+language+".grades.jsonl")
				if clones != "" && !slices.Equal(grades, committed) {
					t.Error("the grades differ from the committed ones")
				}
				grades = committed
			}
			if len(grades) != len(pairs) {
				t.Fatalf("%d grades for %d pairs", len(grades), len(pairs))
			}
			repositories, commits := map[string]bool{}, map[string]int{}
			hits, one, oneRight := 0, 0, 0
			for i, p := range pairs {
				g := grades[i]
				repositories[p.Repository] = true
				if commits[p.Commit]++; commits[p.Commit] > 5 {
					t.Errorf("%s gives more than five pairs", p.Commit)
				}
				if g.Hit {
					hits++
				} else {
					t.Logf("miss: %s %s %s:%d %s %+v: %+v", p.Repository, p.Parent, p.Path, p.Line, p.Name, p.Symbol, g)
				}
				if g.Candidates == 1 {
					one++
					if g.Hit {
						oneRight++
					}
				}
			}
			t.Logf("%d pairs, %d commits, %d repositories, renamed symbol listed %d, one candidate %d, right %d",
				len(pairs), len(commits), len(repositories), hits, one, oneRight)
			if len(pairs) < 40 || one < 20 || len(repositories) < 2 ||
				float64(hits) < 0.95*float64(len(pairs)) || float64(oneRight) < 0.95*float64(one) {
				t.Error("bar unmet")
			}
		})
	}
}

// gradeRenames resolves the mentions of each parent tree once. The reader's result of a file is kept by path and
// content, so the trees of one repository share it.
func gradeRenames(t *testing.T, clones string, pairs []renamePair) []renameGrade {
	type tree struct{ repository, parent string }
	trees := map[tree][]int{}
	for i, p := range pairs {
		at := tree{p.Repository, p.Parent}
		trees[at] = append(trees[at], i)
	}
	jobs := make(chan tree, len(trees))
	for at := range trees {
		jobs <- at
	}
	close(jobs)
	var kept sync.Map
	grades := make([]renameGrade, len(pairs))
	var wait sync.WaitGroup
	for range 3 {
		wait.Go(func() {
			reader, err := lang.New()
			if err != nil {
				t.Error(err)
				return
			}
			defer reader.Close()
			read := func(ctx context.Context, file lang.File) (*lang.Result, error) {
				sum := sha256.Sum256(file.Src)
				key := file.Path + "\x00" + string(sum[:])
				if got, ok := kept.Load(key); ok {
					return got.(*lang.Result), nil
				}
				result, err := reader.Extract(ctx, file)
				if err == nil {
					kept.Store(key, &result)
				}
				return &result, err
			}
			for at := range jobs {
				files, err := parentTree(filepath.Join(clones, strings.ReplaceAll(at.repository, "/", "_")+".git"), at.parent)
				if err != nil {
					t.Errorf("%s %s: %v", at.repository, at.parent, err)
					continue
				}
				got := view.ResolveMentions(context.Background(), files, view.TreeOptions{
					MaxEntries: 1 << 20, MaxFiles: 1 << 20, MaxBytes: 1 << 32, Timeout: time.Hour, Read: read,
				})
				if len(files) > 4096 {
					t.Logf("%s %s holds %d files, over the default file bound", at.repository, at.parent, len(files))
				}
				for _, i := range trees[at] {
					grades[i] = gradeRename(pairs[i], got.Mentions)
				}
			}
		})
	}
	wait.Wait()
	return grades
}

func gradeRename(p renamePair, mentions []view.Mention) renameGrade {
	found := slices.IndexFunc(mentions, func(m view.Mention) bool {
		return m.Path == p.Path && m.Range.Line == uint64(p.Line) && m.Range.Col == uint64(p.Col)
	})
	if found < 0 {
		return renameGrade{Reason: "no-span"}
	}
	m := mentions[found]
	return renameGrade{Candidates: len(m.Candidates), Reason: m.Reason, Hit: slices.ContainsFunc(m.Candidates, func(c view.MentionSymbol) bool {
		name, err := view.AddressPath(c.Address)
		return err == nil && name == p.Symbol.Path && c.Line == p.Symbol.Line
	})}
}

// parentTree reads the Markdown, Go, Python and TypeScript files of one commit.
func parentTree(clone, commit string) (fstest.MapFS, error) {
	raw, err := exec.Command("git", "-C", clone, "archive", "--format=tar", commit).Output()
	if err != nil {
		return nil, err
	}
	files := fstest.MapFS{}
	for archive := tar.NewReader(bytes.NewReader(raw)); ; {
		head, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		if head.Typeflag != tar.TypeReg || !slices.Contains([]string{".md", ".markdown", ".go", ".py", ".pyi", ".ts", ".tsx", ".mts", ".cts"}, path.Ext(head.Name)) {
			continue
		}
		body, err := io.ReadAll(archive)
		if err != nil {
			return nil, err
		}
		files[head.Name] = &fstest.MapFile{Data: body}
	}
}
