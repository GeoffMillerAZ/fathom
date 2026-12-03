package repofacts

// Opt-in native oracles for the fileclass fact (LX-44 B2 and the E6 git
// conformance). The product never runs a tool; these tests do, and only
// when asked:
//
//	FATHOM_FILECLASS_GIT=1     E2/E3 against git check-attr on fixture repos
//	FATHOM_FILECLASS_CORPUS=D  E1, E4 and E5 against go/ast.IsGenerated and
//	                           go list over every checkout under D (module
//	                           cache filled first; GOPROXY=off)

import (
	"bytes"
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
	"sort"
	"strings"
	"testing"
)

func isolatedGitEnv(t *testing.T) []string {
	home := t.TempDir()
	return append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "HOME="+home, "XDG_CONFIG_HOME="+home)
}

// TestFileClassGitConformance: for every attribute fixture E6 admits, the
// rule's E2/E3 verdict equals git check-attr's on a real repository.
func TestFileClassGitConformance(t *testing.T) {
	if os.Getenv("FATHOM_FILECLASS_GIT") == "" {
		t.Skip("opt-in: FATHOM_FILECLASS_GIT=1")
	}
	env := isolatedGitEnv(t)
	ver, _ := exec.Command("git", "--version").Output()
	t.Logf("oracle: %s", bytes.TrimSpace(ver))
	n := 0
	for _, f := range fileclassFixtures {
		if _, ok := f.tree[".gitattributes"]; !ok && !hasNestedAttrs(f.tree) {
			continue
		}
		c := NewFileClasser(f.tree, f.tree.paths())
		if c.macro {
			continue
		}
		dir := t.TempDir()
		for p, body := range f.tree {
			if body == "\x00unreadable" {
				continue
			}
			full := filepath.Join(dir, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		init := exec.Command("git", "init", "-q", dir)
		init.Env = env
		if out, err := init.CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, out)
		}
		for _, attr := range []string{"linguist-generated", "linguist-vendored"} {
			state, value, why := c.attribute(f.file, attr)
			if why != "" {
				continue
			}
			// git renders a value as its text and a state as its name, so
			// the comparison is on git's rendering: `name=unset` and
			// `-name` both print unset, and the fixtures tell them apart.
			want := state
			if state == attrValue {
				want = value
			}
			cmd := exec.Command("git", "-C", dir, "check-attr", "-z", attr, "--", f.file)
			cmd.Env = env
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%s: check-attr: %v", f.name, err)
			}
			parts := strings.Split(string(out), "\x00")
			if len(parts) < 3 {
				t.Fatalf("%s: check-attr -z output %q", f.name, out)
			}
			if got := parts[2]; got != want {
				t.Errorf("%s %s %s: rule %q, git %q", f.rule, f.name, attr, want, got)
			}
			n++
		}
	}
	t.Logf("git conformance: %d verdicts compared", n)
	if n < 20 {
		t.Fatalf("only %d verdicts compared", n)
	}
}

func hasNestedAttrs(m memTree) bool {
	for p := range m {
		if strings.HasSuffix(p, "/.gitattributes") {
			return true
		}
	}
	return false
}

// osTree reads a checkout for the corpus oracle test.
func listTree(t *testing.T, root string) []string {
	var ps []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			ps = append(ps, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(ps)
	return ps
}

type cellCount struct {
	OPos, ONeg, Agree, FalsePos, FalseNeg, Unknown, NoVerdict, BlockOnly int
	BlockOnlyFiles                                                       []string
}

func (c cellCount) String() string {
	return fmt.Sprintf("oracle+ %d oracle- %d agree %d rule-only %d oracle-only %d unknown %d no-verdict %d block-only %d",
		c.OPos, c.ONeg, c.Agree, c.FalsePos, c.FalseNeg, c.Unknown, c.NoVerdict, c.BlockOnly)
}

// TestFileClassCorpusOracle grades E1 and E5 (and E4 where a pool module
// vendors) on every checkout under FATHOM_FILECLASS_CORPUS.
func TestFileClassCorpusOracle(t *testing.T) {
	corpus := os.Getenv("FATHOM_FILECLASS_CORPUS")
	if corpus == "" {
		t.Skip("opt-in: FATHOM_FILECLASS_CORPUS=<dir of checkouts>")
	}
	ver, _ := exec.Command("go", "version").Output()
	t.Logf("oracle: %s", bytes.TrimSpace(ver))
	entries, err := os.ReadDir(corpus)
	if err != nil {
		t.Fatal(err)
	}
	var gen, test, vend cellCount
	var listFailed []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		root := filepath.Join(corpus, e.Name())
		paths := listTree(t, root)
		var gofiles []string
		mods := map[string]bool{}
		for _, p := range paths {
			if strings.HasSuffix(p, ".go") {
				gofiles = append(gofiles, p)
			}
			if path.Base(p) == "go.mod" {
				mods[path.Dir(p)] = true
			}
		}
		if len(gofiles) == 0 {
			continue
		}
		r, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		c := NewFileClasser(RootTree(r), paths)
		otest, failed := goListTests(t, root, gofiles, mods)
		listFailed = append(listFailed, failed...)
		for _, p := range gofiles {
			fc := c.Classify(p)
			has := func(rule string) bool {
				for _, m := range fc.Matches {
					if m.Rule == rule {
						return true
					}
				}
				return false
			}
			if src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p))); err != nil {
				gen.NoVerdict++
			} else {
				gradeE1(&gen, src, fc, fmt.Sprintf("%s/%s", e.Name(), p), t)
			}
			switch v := otest[p]; v {
			case "pos", "neg":
				grade(&test, v == "pos", has("E5"), false, fmt.Sprintf("%s/%s", e.Name(), p), t)
			default:
				test.NoVerdict++
			}
			if has("E4") {
				vend.Agree++
			}
		}
		r.Close()
	}
	t.Logf("E1 generated: %s", gen)
	t.Logf("E1 block-only files (%d): %v", len(gen.BlockOnlyFiles), gen.BlockOnlyFiles)
	t.Logf("E5 test: %s", test)
	t.Logf("E4 vendored: rule positives %d (no pool module vendors under go.mod)", vend.Agree)
	t.Logf("go list failed: %d modules %v", len(listFailed), listFailed)
	if gen.e1Disagrees() || test.FalsePos != 0 || test.FalseNeg != 0 {
		t.Errorf("disagreement: E1 %s; E5 %s", gen, test)
	}
}

// gradeE1 grades one .go file's E1 verdict in fc against go/ast.IsGenerated
// on src. The note's named divergence, a file the oracle calls generated
// only through a `/*` comment before the package clause, is counted and
// listed by name outside the disagreement count; every other oracle-only
// file is a disagreement.
func gradeE1(c *cellCount, src []byte, fc FileClass, name string, t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		c.NoVerdict++
		return
	}
	o := ast.IsGenerated(f)
	e1, unknown := false, false
	for _, m := range fc.Matches {
		e1 = e1 || m.Rule == "E1"
	}
	for _, u := range fc.Unknown {
		unknown = unknown || strings.HasPrefix(u, "E1:")
	}
	if o && !e1 && !unknown && blockOnlyGenerated(f) {
		c.BlockOnly++
		c.BlockOnlyFiles = append(c.BlockOnlyFiles, name)
		t.Logf("block-only: %s", name)
		return
	}
	grade(c, o, e1, unknown, name, t)
}

// blockOnlyGenerated reports whether the comments that make
// go/ast.IsGenerated true on f are all `/*` comments: some `/*` comment
// before the package clause carries a line in the generated form, and no
// `//` comment there does.
func blockOnlyGenerated(f *ast.File) bool {
	block, line := false, false
	for _, g := range f.Comments {
		for _, cm := range g.List {
			if cm.Pos() > f.Package {
				return block && !line
			}
			for _, l := range strings.Split(cm.Text, "\n") {
				rest, ok := strings.CutPrefix(l, "// Code generated ")
				if !ok || !strings.HasSuffix(rest, " DO NOT EDIT.") {
					continue
				}
				if strings.HasPrefix(cm.Text, "/*") {
					block = true
				} else {
					line = true
				}
			}
		}
	}
	return block && !line
}

// e1Disagrees is the B2 disagreement check for E1: block-only files are
// outside it.
func (c cellCount) e1Disagrees() bool { return c.FalsePos != 0 || c.FalseNeg != 0 }

// TestFileClassE1GradeCatchesALineMiss is round 1 item 4: a file whose
// `//` marker the product misses is a disagreement, and only a file the
// oracle calls generated through a `/*` comment alone is block-only.
func TestFileClassE1GradeCatchesALineMiss(t *testing.T) {
	var line, block cellCount
	gradeE1(&line, []byte(gen+"package p\n"), FileClass{Primary: ClassUndecided}, "line.go", t)
	if !line.e1Disagrees() || line.BlockOnly != 0 {
		t.Errorf("a missed // marker: %s, want a disagreement and no block-only file", line)
	}
	gradeE1(&block, []byte("/*\n"+gen+"*/\npackage p\n"), FileClass{Primary: ClassUndecided}, "block.go", t)
	if block.e1Disagrees() || block.BlockOnly != 1 || len(block.BlockOnlyFiles) != 1 || block.BlockOnlyFiles[0] != "block.go" {
		t.Errorf("a /* marker: %s %v, want one block-only file and no disagreement", block, block.BlockOnlyFiles)
	}
}

func grade(c *cellCount, oracle, rule, unknown bool, name string, t *testing.T) {
	if oracle {
		c.OPos++
	} else {
		c.ONeg++
	}
	switch {
	case unknown:
		c.Unknown++
	case oracle == rule:
		c.Agree++
	case rule:
		c.FalsePos++
		t.Logf("rule-only: %s", name)
	default:
		c.FalseNeg++
		t.Logf("oracle-only: %s", name)
	}
}

// goListTests runs go list per module over every directory holding a .go
// file outside testdata and vendor, and maps each listed file to pos (a
// TestGoFiles, XTestGoFiles or ignored _test.go entry) or neg.
func goListTests(t *testing.T, root string, gofiles []string, mods map[string]bool) (map[string]string, []string) {
	modOf := func(p string) string {
		for d := path.Dir(p); ; d = path.Dir(d) {
			if mods[d] {
				return d
			}
			if d == "." || d == "/" {
				return ""
			}
		}
	}
	byMod := map[string]map[string]bool{}
	for _, p := range gofiles {
		m := modOf(p)
		segs := strings.Split(path.Dir(p), "/")
		skip := m == ""
		for _, s := range segs {
			if s == "testdata" || s == "vendor" {
				skip = true
			}
		}
		if skip {
			continue
		}
		if byMod[m] == nil {
			byMod[m] = map[string]bool{}
		}
		byMod[m][path.Dir(p)] = true
	}
	out := map[string]string{}
	var failed []string
	var keys []string
	for m := range byMod {
		keys = append(keys, m)
	}
	sort.Strings(keys)
	for _, m := range keys {
		var args []string
		for d := range byMod[m] {
			rel := strings.TrimPrefix(strings.TrimPrefix(d, m), "/")
			if m == "." {
				rel = d
			}
			if rel == "." {
				rel = ""
			}
			args = append(args, "./"+rel)
		}
		sort.Strings(args)
		cmd := exec.Command("go", append([]string{"list", "-e", "-json"}, args...)...)
		cmd.Dir = filepath.Join(root, filepath.FromSlash(m))
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod")
		data, _ := cmd.Output()
		dec := json.NewDecoder(bytes.NewReader(data))
		n := 0
		for dec.More() {
			var p struct {
				Dir                                                          string
				GoFiles, CgoFiles, TestGoFiles, XTestGoFiles, IgnoredGoFiles []string
			}
			if dec.Decode(&p) != nil {
				break
			}
			n++
			rd, _ := filepath.Rel(root, p.Dir)
			rd = filepath.ToSlash(rd)
			for _, l := range [][]string{p.GoFiles, p.CgoFiles} {
				for _, f := range l {
					out[path.Join(rd, f)] = "neg"
				}
			}
			for _, f := range p.IgnoredGoFiles {
				if strings.HasSuffix(f, "_test.go") {
					out[path.Join(rd, f)] = "pos"
				} else {
					out[path.Join(rd, f)] = "neg"
				}
			}
			for _, l := range [][]string{p.TestGoFiles, p.XTestGoFiles} {
				for _, f := range l {
					out[path.Join(rd, f)] = "pos"
				}
			}
		}
		if n == 0 {
			failed = append(failed, filepath.Base(root)+"/"+m)
		}
	}
	return out, failed
}
