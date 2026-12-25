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
	"go/types"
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
const spliceCorpusDigest = "09d884b204021246ba238d1528ecee66a9dc969cab16aa4ca2662d581d11ba08"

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

// keyedUnits reads a file as named things: each function, spec and import with
// its comments, the package name and each comment outside them. A key holds its
// texts, sorted. It is written apart from splice.go and align.
func keyedUnits(src []byte) (map[string][]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	type unit struct {
		key         string
		first, last int
		text        strings.Builder
	}
	var units []*unit
	offset := func(pos token.Pos) int { return fset.Position(pos).Offset }
	add := func(key string, node ast.Node, docs ...*ast.CommentGroup) {
		u := &unit{key: key, first: offset(node.Pos()), last: offset(node.End())}
		for _, doc := range docs {
			if doc != nil {
				u.first, u.last = min(u.first, offset(doc.Pos())), max(u.last, offset(doc.End()))
			}
		}
		units = append(units, u)
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			key := "func " + d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				key = "func " + types.ExprString(d.Recv.List[0].Type) + "." + d.Name.Name
			}
			add(key, d, d.Doc)
		case *ast.GenDecl:
			// The doc comment of a declaration without parentheses is its spec's.
			doc := d.Doc
			if d.Lparen.IsValid() {
				doc = nil
			}
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.ImportSpec:
					name := ""
					if s.Name != nil {
						name = s.Name.Name
					}
					add("import "+s.Path.Value+" "+name, s, doc, s.Doc, s.Comment)
				case *ast.TypeSpec:
					add("type "+s.Name.Name, s, doc, s.Doc, s.Comment)
				case *ast.ValueSpec:
					var names []string
					for _, n := range s.Names {
						names = append(names, n.Name)
					}
					add(d.Tok.String()+" "+strings.Join(names, ","), s, doc, s.Doc, s.Comment)
				}
			}
		}
	}
	out := map[string][]string{"package": {file.Name.Name}}
	set := token.NewFileSet()
	var s scanner.Scanner
	s.Init(set.AddFile("", -1, len(src)), src, nil, scanner.ScanComments)
	at := 0
	for {
		pos, tok, text := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON {
			continue
		}
		off := set.Position(pos).Offset
		for at < len(units) && off >= units[at].last {
			at++
		}
		text = strings.ReplaceAll(text, "\r", "")
		if at < len(units) && off >= units[at].first {
			fmt.Fprintf(&units[at].text, "%s %s\n", tok, text)
		} else if tok == token.COMMENT {
			out["comment "+text] = append(out["comment "+text], text)
		}
	}
	for _, u := range units {
		key, text := u.key, u.text.String()
		// A file may hold many of these, so each text is its own thing.
		if key == "func init" || key == "func _" || strings.HasSuffix(key, " _") {
			key += "\n" + text
		}
		out[key] = append(out[key], text)
		slices.Sort(out[key])
	}
	return out, nil
}

// spliceFaults merges the keyed units of three sides and names each thing the
// merged file does not hold exactly so: the text of the side that changed it,
// or else of the base. It names no comment text.
func spliceFaults(base, ours, theirs, merged []byte) ([]string, error) {
	var held [4]map[string][]string
	keys := map[string]bool{}
	for i, src := range [][]byte{base, ours, theirs, merged} {
		units, err := keyedUnits(src)
		if err != nil {
			return nil, err
		}
		held[i] = units
		for key := range units {
			keys[key] = true
		}
	}
	var out []string
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		b, o, t, have := held[0][key], held[1][key], held[2][key], held[3][key]
		want := o
		switch {
		case slices.Equal(o, b):
			want = t
		case slices.Equal(t, b), slices.Equal(o, t):
		default:
			out = append(out, "changed by both sides: "+spliceName(key))
			continue
		}
		if slices.Equal(have, want) {
			continue
		}
		fault := "lost"
		switch {
		case slices.ContainsFunc(have, func(text string) bool {
			return !slices.Contains(b, text) && !slices.Contains(o, text) && !slices.Contains(t, text)
		}):
			fault = "held by neither side"
		case len(have) > len(want):
			fault = "doubled"
		case len(have) == len(want):
			fault = "a change lost"
		}
		out = append(out, fault+": "+spliceName(key))
	}
	return out, nil
}

// spliceName is a key without what may hold the text of a file.
func spliceName(key string) string {
	if strings.HasPrefix(key, "comment ") {
		return "a comment"
	}
	name, _, _ := strings.Cut(key, "\n")
	return name
}

// The check sees a lost, a doubled and a foreign unit, and takes each change
// of one side.
func TestSpliceFaultsSeeEachFault(t *testing.T) {
	const base = "package p\n\nimport \"a\"\n\n// Part.\n\nfunc F() {}\n\nfunc G() {}\n"
	const ours = "package p\n\nimport (\n\t\"a\"\n\t\"b\"\n)\n\n// Part.\n\nfunc F() { b.B() }\n\nfunc G() {}\n"
	const theirs = "package p\n\nimport (\n\t\"a\"\n\t\"c\"\n)\n\n// Part.\n\nfunc F() {}\n"
	const good = "package p\n\nimport (\n\t\"a\"\n\t\"b\"\n\t\"c\"\n)\n\n// Part.\n\nfunc F() { b.B() }\n"
	for name, c := range map[string]struct {
		old, new string
		want     string
	}{
		"each change once":  {"", "", ""},
		"a lost change":     {"b.B()", "", "a change lost: func F"},
		"a lost import":     {"\t\"c\"\n", "", `lost: import "c" `},
		"a lost comment":    {"// Part.\n", "", "lost: a comment"},
		"a removed symbol":  {"b.B() }\n", "b.B() }\n\nfunc G() {}\n", "doubled: func G"},
		"a doubled symbol":  {"b.B() }\n", "b.B() }\n\nfunc F() { b.B() }\n", "doubled: func F"},
		"a doubled comment": {"// Part.\n", "// Part.\n\n// Part.\n", "doubled: a comment"},
		"a foreign symbol":  {"b.B() }\n", "b.B() }\n\nfunc H() {}\n", "held by neither side: func H"},
	} {
		got, err := spliceFaults([]byte(base), []byte(ours), []byte(theirs), []byte(strings.Replace(good, c.old, c.new, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(got, "; ") != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The causes a merged file may differ from the committed one for.
const (
	spliceOtherFile = "other-file" // a change in another file of the merge, which File names
	spliceExtraEdit = "extra-edit" // an edit people made that neither side made
)

type spliceDifference struct {
	Project string `json:"project"`
	Merge   string `json:"merge"`
	Path    string `json:"path"`
	Cause   string `json:"cause"`
	File    string `json:"file,omitempty"`
}

// spliceDifferences reads the list beside cases.json of the merged files that
// differ from the committed ones, keyed by project, merge and path.
func spliceDifferences(t *testing.T, row string) map[string]spliceDifference {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "calibration", "oracles", "lang-library", row, "differences.json"))
	if err != nil {
		t.Fatal(err)
	}
	var list []spliceDifference
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]spliceDifference{}
	for _, d := range list {
		key := d.Project + " " + d.Merge + " " + d.Path
		if d.Cause != spliceExtraEdit && (d.Cause != spliceOtherFile || d.File == "" || d.File == d.Path) {
			t.Errorf("%s: cause %q with file %q", key, d.Cause, d.File)
		}
		if _, twice := out[key]; twice {
			t.Errorf("%s: listed twice", key)
		}
		out[key] = d
	}
	return out
}

// spliceMiss merges one case. faults is what is lost, doubled or foreign in the
// merged file, and differs says it is not the file people committed.
func spliceMiss(t *testing.T, reader *lang.Reader, c spliceCase) (got change.Splice, faults []string, differs bool) {
	t.Helper()
	got, err := change.SpliceFile(t.Context(), reader, c.Path, c.src[0], c.src[1], c.src[2])
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != change.SpliceMerged {
		return got, nil, false
	}
	have, err := goUnits(got.Merged)
	if err != nil {
		return got, []string{"the merged file does not parse"}, true
	}
	if faults, err = spliceFaults(c.src[0], c.src[1], c.src[2], got.Merged); err != nil {
		t.Fatal(err)
	}
	want, err := goUnits(c.src[3])
	return got, faults, err != nil || !slices.Equal(have, want)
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
	if got, faults, differs := spliceMiss(t, reader, fixture); got.Status != change.SpliceMerged || len(faults) != 0 || differs {
		t.Errorf("fixture: %s %s %q, differs %v", got.Status, got.Reason, faults, differs)
	}
	listed := spliceDifferences(t, "lp2-64b")
	dir := os.Getenv("FATHOM_LP2_64B_ORACLE")
	if dir == "" {
		t.Log("set FATHOM_LP2_64B_ORACLE to the folder record.py writes to replay the recorded merges")
		return
	}
	only := os.Getenv("FATHOM_LP2_64B_PROJECTS")
	projects := map[string]bool{}
	reasons := map[string]map[string]int{"clean": {}, "conflict": {}}
	files, merged, differing := map[string]int{}, map[string]int{}, map[string]int{}
	for _, c := range spliceCorpus(t, dir, spliceCorpusDigest) {
		if only != "" && !strings.Contains(only, c.Project) {
			continue
		}
		where := c.Project + " " + c.Merge[:12] + " " + c.Path
		projects[c.Project] = true
		files[c.Git]++
		got, faults, differs := spliceMiss(t, reader, c)
		key := c.Project + " " + c.Merge + " " + c.Path
		entry, isListed := listed[key]
		delete(listed, key)
		if got.Status != change.SpliceMerged {
			if isListed {
				t.Errorf("%s: listed as differing and refused", where)
			}
			reasons[c.Git][got.Reason]++
			if c.Git == "clean" {
				t.Logf("git merges and splice refuses: %s: %s %s", where, got.Reason, got.At)
			}
			continue
		}
		merged[c.Git]++
		if len(faults) != 0 {
			t.Errorf("%s: %s, git %s", where, strings.Join(faults, "; "), c.Git)
		}
		switch {
		case differs && !isListed:
			t.Errorf("%s: differs from the committed file and is not listed, git %s", where, c.Git)
		case !differs && isListed:
			t.Errorf("%s: listed as differing and does not differ", where)
		case differs:
			differing[entry.Cause]++
		}
		if keep := os.Getenv("FATHOM_LP2_64B_MISSES"); keep != "" && (differs || len(faults) != 0) {
			if err := os.WriteFile(filepath.Join(keep, c.Blobs[3]+".go"), got.Merged, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// An entry left over names no merged file of the corpus.
	for key, d := range listed {
		if only == "" || strings.Contains(only, d.Project) {
			t.Errorf("%s: listed and not merged", key)
		}
	}
	t.Logf("differing by cause: %v", differing)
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
