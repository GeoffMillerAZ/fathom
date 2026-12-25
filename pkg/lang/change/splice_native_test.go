package change_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

// spliceCorpusDigest pins the cases.json that record.py writes from its pins or from the list beside it.
const spliceCorpusDigest = "09fb5a58cac5400c2d99cab66f89b09563c74fa165c00c93d991f3da17e7be3d"

// The bar of LP2-64b.
const (
	spliceProjects  = 5
	spliceFiles     = 200
	spliceConflicts = 60
	spliceResolved  = 15
)

type spliceCase struct {
	Project string    `json:"project"`
	Merge   string    `json:"merge"`
	Path    string    `json:"path"`
	Blobs   [4]string `json:"blobs"` // base, ours, theirs, merged
	Git     string    `json:"git"`   // clean or conflict
	src     [4][]byte
}

// goUnits reads a file as go/scanner sees it: the tokens and comment text of
// each declaration, and of each run of lines between two of them. A
// declaration is one function, one spec of a group or one import, with its doc
// comment. The units are sorted, so their order in the file does not count.
func goUnits(src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	type span struct{ first, last int }
	var spans []span
	add := func(node ast.Node, doc *ast.CommentGroup) {
		start := node.Pos()
		if doc != nil {
			start = doc.Pos()
		}
		spans = append(spans, span{fset.Position(start).Line, fset.Position(node.End()).Line})
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			add(d, d.Doc)
		case *ast.GenDecl:
			if !d.Lparen.IsValid() {
				add(d, d.Doc)
				continue
			}
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.ImportSpec:
					add(s, s.Doc)
				case *ast.TypeSpec:
					add(s, s.Doc)
				case *ast.ValueSpec:
					add(s, s.Doc)
				}
			}
		}
	}
	// Even units are gaps and odd ones declarations.
	units := make([]strings.Builder, 2*len(spans)+1)
	set := token.NewFileSet()
	var s scanner.Scanner
	s.Init(set.AddFile("", -1, len(src)), src, nil, scanner.ScanComments)
	at := 0
	for {
		pos, tok, text := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && text != ";" {
			continue // the scanner put it at a line end
		}
		line := set.Position(pos).Line
		for at < len(spans) && line > spans[at].last {
			at++
		}
		unit := 2 * at
		if at < len(spans) && line >= spans[at].first {
			unit++
		}
		fmt.Fprintf(&units[unit], "%s %s\n", tok, strings.ReplaceAll(text, "\r", ""))
	}
	var out []string
	for i := range units {
		if text := units[i].String(); text != "" {
			out = append(out, []string{"gap\n", "declaration\n"}[i%2]+text)
		}
	}
	slices.Sort(out)
	return out, nil
}

// The comparison sees each kind of difference and no order.
func TestSpliceUnitsSeeEachDifference(t *testing.T) {
	units := func(src string) []string {
		out, err := goUnits([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	const src = "package p\n\nimport (\n\t\"a\"\n\t\"b\"\n)\n\n// F is.\nfunc F() {}\n\n// Section.\n\nfunc G() {} // end\n\nfunc H() {}\n"
	want := units(src)
	for name, c := range map[string]struct {
		old, new string
		same     bool
	}{
		"order of imports":   {"\t\"a\"\n\t\"b\"\n", "\t\"b\"\n\t\"a\"\n", true},
		"layout":             {"func F() {}", "func F() {\n}", true},
		"order of functions": {"func G() {} // end\n\nfunc H() {}\n", "func H() {}\n\nfunc G() {} // end\n", true},
		"a doc comment":      {"F is", "F was", false},
		"a gap comment":      {"Section", "Part", false},
		"a trailing comment": {"// end", "// End", false},
		"a token":            {"func H() {}", "func H() { F() }", false},
		"a lost comment":     {"// Section.\n\n", "", false},
		"an import":          {"\t\"b\"\n", "", false},
	} {
		if got := units(strings.Replace(src, c.old, c.new, 1)); slices.Equal(got, want) != c.same {
			t.Errorf("%s: same %v, want %v", name, !c.same, c.same)
		}
	}
}

// gitConflicts runs git merge-file on the three sides, given as files.
func gitConflicts(t *testing.T, base, ours, theirs string) bool {
	t.Helper()
	cmd := exec.Command("git", "merge-file", "-p", ours, base, theirs)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() <= 127 {
		return true
	}
	if err != nil {
		t.Fatal(err)
	}
	return false
}

func spliceCorpus(t *testing.T, dir, digest string) []spliceCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != digest {
		t.Fatalf("cases.json is not the pinned corpus: %x", sum)
	}
	var cases []spliceCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		var files [4]string
		for side, id := range c.Blobs {
			files[side] = filepath.Join(dir, "blobs", id)
			src, err := os.ReadFile(files[side])
			if err != nil {
				t.Fatal(err)
			}
			cases[i].src[side] = append([]byte{}, src...)
		}
		if conflict := gitConflicts(t, files[0], files[1], files[2]); conflict != (c.Git == "conflict") {
			t.Errorf("%s %s %s: recorded as %s", c.Project, c.Merge, c.Path, c.Git)
		}
	}
	return cases
}

// spliceMiss merges one case and compares it with the file people committed. It
// returns what differs, "" when nothing does.
func spliceMiss(t *testing.T, reader *lang.Reader, c spliceCase) (change.Splice, string) {
	t.Helper()
	got, err := change.SpliceFile(t.Context(), reader, c.Path, c.src[0], c.src[1], c.src[2])
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != change.SpliceMerged {
		return got, ""
	}
	have, err := goUnits(got.Merged)
	if err != nil {
		return got, "the merged file does not parse"
	}
	want, err := goUnits(c.src[3])
	if err != nil {
		return got, "the committed file does not parse"
	}
	held := map[string]bool{}
	for _, side := range c.src[1:3] {
		units, err := goUnits(side)
		if err != nil {
			t.Fatal(err)
		}
		for _, unit := range units {
			held[unit] = true
		}
	}
	unheld := func(units []string) (n int) {
		for _, unit := range units {
			if !held[unit] {
				n++
			}
		}
		return n
	}
	if n := unheld(have); n != 0 {
		return got, fmt.Sprintf("the merged file holds %d units that neither side holds", n)
	}
	if !slices.Equal(have, want) {
		return got, fmt.Sprintf("differs from the committed file, which holds %d units that neither side holds", unheld(want))
	}
	return got, ""
}

// One hand written merge always runs. The recorded merges run when
// FATHOM_LP2_64B_ORACLE names the folder record.py filled.
func TestSpliceEqualsRecordedGoMerges(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	fixture := spliceCase{Path: "shop.go"}
	for i, name := range []string{"base", "ours", "theirs", "merged"} {
		if fixture.src[i], err = os.ReadFile(filepath.Join("testdata", "splice", name+".go")); err != nil {
			t.Fatal(err)
		}
	}
	if got, miss := spliceMiss(t, reader, fixture); got.Status != change.SpliceMerged || miss != "" {
		t.Errorf("fixture: %s %s %s", got.Status, got.Reason, miss)
	}
	dir := os.Getenv("FATHOM_LP2_64B_ORACLE")
	if dir == "" {
		t.Log("set FATHOM_LP2_64B_ORACLE to the folder record.py writes to replay the recorded merges")
		return
	}
	only := os.Getenv("FATHOM_LP2_64B_PROJECTS")
	projects := map[string]bool{}
	reasons := map[string]map[string]int{"clean": {}, "conflict": {}}
	files, merged := map[string]int{}, map[string]int{}
	for _, c := range spliceCorpus(t, dir, spliceCorpusDigest) {
		if only != "" && !strings.Contains(only, c.Project) {
			continue
		}
		where := c.Project + " " + c.Merge[:12] + " " + c.Path
		projects[c.Project] = true
		files[c.Git]++
		got, miss := spliceMiss(t, reader, c)
		if got.Status != change.SpliceMerged {
			reasons[c.Git][got.Reason]++
			if c.Git == "clean" {
				t.Logf("git merges and splice refuses: %s: %s %s", where, got.Reason, got.At)
			}
			continue
		}
		merged[c.Git]++
		if miss != "" {
			t.Errorf("%s: %s, git %s", where, miss, c.Git)
			if keep := os.Getenv("FATHOM_LP2_64B_MISSES"); keep != "" {
				if err := os.WriteFile(filepath.Join(keep, c.Blobs[3]+".go"), got.Merged, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	t.Logf("%d projects, files %v, merged %v", len(projects), files, merged)
	for _, kind := range slices.Sorted(maps.Keys(reasons)) {
		t.Logf("%s refused: %v", kind, reasons[kind])
	}
	if only == "" && (len(projects) < spliceProjects || files["clean"]+files["conflict"] < spliceFiles || files["conflict"] < spliceConflicts) {
		t.Error("the corpus is under the bar")
	}
	if only == "" && merged["conflict"] < spliceResolved {
		t.Errorf("%d git conflicts resolved, want %d", merged["conflict"], spliceResolved)
	}
}
