package change_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const receiptOracle = "../../../calibration/oracles/lang-library/lp2-53b/"

type receiptSubject struct {
	Subject    string `json:"subject"`
	Repository string `json:"repository"`
	Revision   string `json:"revision"`
}

// receiptCase is one commit: counts and positions only.
type receiptCase struct {
	Subject      string   `json:"subject"`
	Commit       string   `json:"commit"`
	Declarations int      `json:"declarations"`
	Gaps         int      `json:"gaps"`
	AddedRemoved int      `json:"added_removed"`
	Lines        int      `json:"lines"`
	EqualChoice  int      `json:"equal_choice"` // listed lines in no region that git could as well have left unlisted
	Answer       string   `json:"answer"`
	Unknown      []string `json:"unknown,omitempty"` // reasons
	LeftOff      bool     `json:"left_off"`
	PatchForm    string   `json:"patch_form,omitempty"` // same, binary or differs
	Failures     []string `json:"failures,omitempty"`
	// The counts below are read for LP2-53c only.
	Nested     int    `json:"nested,omitempty"` // changed declarations that are members of a class
	Decorated  int    `json:"decorated,omitempty"`
	Overloads  int    `json:"overloads,omitempty"`
	Arrows     int    `json:"arrows,omitempty"`
	TriviaDecl int    `json:"trivia_declaration,omitempty"` // listed comment lines the segment view gives a declaration
	TriviaGap  int    `json:"trivia_gap,omitempty"`
	Without    string `json:"without,omitempty"` // the answer with one declaration left off
	Named      bool   `json:"named,omitempty"`
}

// receiptLanguage is the native reader of one language. changed lists the declared addresses of one file changed on
// both sides, and count adds what else the row counts. eachNamed makes a miss with one declaration left off a
// failure of the case. Otherwise it is only recorded, as a share is graded.
type receiptLanguage struct {
	reads     func(path string) bool
	changed   func(path string, old, new []byte, count *receiptCase) (decls, gaps []string, err error)
	eachNamed bool
}

var goReceipt = receiptLanguage{
	reads: func(path string) bool { return strings.HasSuffix(path, ".go") },
	changed: func(path string, old, new []byte, _ *receiptCase) ([]string, []string, error) {
		return nativeChanged(path, old, new)
	},
	eachNamed: true,
}

// nativeKey is the key fathom-lang gives a declaration read from one file: a method or a field is keyed by its
// type twice, everything else by its package.
func nativeKey(pkg, name string) string {
	if owner, _, ok := strings.Cut(name, "."); ok {
		return owner + "." + name
	}
	return pkg + "." + name
}

// embeddedName is the field name of an embedded type.
func embeddedName(t ast.Expr) *ast.Ident {
	switch x := t.(type) {
	case *ast.StarExpr:
		return embeddedName(x.X)
	case *ast.IndexExpr:
		return embeddedName(x.X)
	case *ast.IndexListExpr:
		return embeddedName(x.X)
	case *ast.SelectorExpr:
		return x.Sel
	case *ast.Ident:
		return x
	}
	return ast.NewIdent("_")
}

// nativeUnits reads one side of a Go file with go/ast: the whole lines of each declaration by name, and of each
// gap by "#NAME". A struct's lines outside its fields are the gap of the struct.
func nativeUnits(src []byte) (map[string][]string, error) {
	out := map[string][]string{}
	if src == nil {
		return out, nil
	}
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "f.go", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var decls []nativeDecl
	add := func(name, container string, doc *ast.CommentGroup, n ast.Node) {
		first := set.PositionFor(n.Pos(), false).Line
		if doc != nil {
			first = set.PositionFor(doc.Pos(), false).Line
		}
		key := nativeKey(file.Name.Name, name)
		decls = append(decls, nativeDecl{name: key, gap: key[strings.IndexByte(key, '.')+1:], container: container, first: first, last: set.PositionFor(n.End(), false).Line})
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) == 1 {
				t := d.Recv.List[0].Type
				for {
					switch x := t.(type) {
					case *ast.StarExpr:
						t = x.X
						continue
					case *ast.IndexExpr:
						t = x.X
						continue
					case *ast.IndexListExpr:
						t = x.X
						continue
					case *ast.Ident:
						name = x.Name + "." + name
					}
					break
				}
			}
			add(name, "", d.Doc, d)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				var node ast.Node = spec
				var doc *ast.CommentGroup
				if !d.Lparen.IsValid() {
					node, doc = d, d.Doc
				}
				switch s := spec.(type) {
				case *ast.ValueSpec:
					if doc == nil {
						doc = s.Doc
					}
					for _, n := range s.Names {
						if n.Name != "_" {
							add(n.Name, "", doc, node)
						}
					}
				case *ast.TypeSpec:
					if doc == nil {
						doc = s.Doc
					}
					add(s.Name.Name, "", doc, node)
					if st, ok := s.Type.(*ast.StructType); ok {
						for _, f := range st.Fields.List {
							names := f.Names
							if len(names) == 0 {
								names = []*ast.Ident{embeddedName(f.Type)}
							}
							for _, n := range names {
								if n.Name != "_" {
									add(s.Name.Name+"."+n.Name, nativeKey(file.Name.Name, s.Name.Name), f.Doc, f)
								}
							}
						}
					}
				}
			}
		}
	}
	return unitsOf(src, decls), nil
}

// nativeDecl is one declaration a native parser lists. gap names the text of a container around its members.
type nativeDecl struct {
	name, gap, container string
	first, last          int
}

// unitsOf gives the whole lines of src to the declarations that hold them.
func unitsOf(src []byte, decls []nativeDecl) map[string][]string {
	out := map[string][]string{}
	lines := bytes.SplitAfter(src, []byte("\n"))
	owners := make([][]nativeDecl, len(lines))
	for _, d := range decls {
		for l := d.first; l <= d.last && l <= len(lines); l++ {
			owners[l-1] = append(owners[l-1], d)
		}
	}
	chunk, previous := map[string]int{}, map[string]int{}
	for i, line := range lines {
		if len(line) == 0 {
			continue
		}
		var names []string
		for _, o := range owners[i] {
			if slices.ContainsFunc(owners[i], func(m nativeDecl) bool {
				return m.container == o.name && (m.first != o.first || m.last != o.last)
			}) {
				continue
			}
			names = append(names, o.name)
		}
		switch {
		case len(names) == 0:
			names = []string{"#<file>"}
		case len(names) == 1:
			// A name is a container only where this declaration of it holds another.
			for _, o := range owners[i] {
				if o.name == names[0] && slices.ContainsFunc(decls, func(m nativeDecl) bool {
					return m.container == o.name && o.first <= m.first && m.last <= o.last && (m.first != o.first || m.last != o.last)
				}) {
					names = []string{"#" + o.gap}
					break
				}
			}
		}
		for _, n := range names {
			// One entry per run of lines, except that a gap reads as one text.
			if at, ok := previous[n]; ok && (at == i-1 || n[0] == '#') && !(n[0] != '#' && strings.HasSuffix(n, ".init")) {
				out[n][chunk[n]] += string(line)
			} else {
				chunk[n] = len(out[n])
				out[n] = append(out[n], string(line))
			}
			previous[n] = i
		}
	}
	return out
}

// nativeChanged lists the declared addresses go/ast gives for one changed file.
func nativeChanged(path string, old, new []byte) (decls, gaps []string, err error) {
	a, err := nativeUnits(old)
	if err != nil {
		return nil, nil, err
	}
	b, err := nativeUnits(new)
	if err != nil {
		return nil, nil, err
	}
	for _, n := range changedUnits(a, b) {
		if n[0] == '#' {
			gaps = append(gaps, path+"#"+n)
		} else {
			decls = append(decls, lang.FormatSymbolAddress(path, n, ""))
		}
	}
	slices.Sort(decls)
	slices.Sort(gaps)
	return decls, gaps, nil
}

// changedUnits names the units whose text differs between the two sides.
func changedUnits(a, b map[string][]string) (out []string) {
	names := map[string]bool{}
	for n := range a {
		names[n] = true
	}
	for n := range b {
		names[n] = true
	}
	for n := range names {
		x, y := slices.Clone(a[n]), slices.Clone(b[n])
		slices.Sort(x)
		slices.Sort(y)
		if !slices.Equal(x, y) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func git(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "core.quotepath=false", "-c", "core.autocrlf=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.invalid", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.invalid")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v", args[0], err)
	}
	return out
}

// gitLines returns the offsets of the lines git diff -U0 lists, by side and path.
func gitLines(diff []byte, sides [2]fs.FS) [2]map[string][]int {
	out := [2]map[string][]int{{}, {}}
	var names [2]string
	header := false
	for _, line := range strings.Split(string(diff), "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			header, names = true, [2]string{}
		case header && strings.HasPrefix(line, "--- a/"):
			names[0] = strings.TrimSuffix(line[6:], "\t")
		case header && strings.HasPrefix(line, "+++ b/"):
			names[1] = strings.TrimSuffix(line[6:], "\t")
		case strings.HasPrefix(line, "@@ "):
			header = false
			fields := strings.Fields(line)
			for i := range 2 {
				from, count, ok := strings.Cut(fields[i+1][1:], ",")
				first, _ := strconv.Atoi(from)
				n := 1
				if ok {
					n, _ = strconv.Atoi(count)
				}
				if n == 0 || names[i] == "" {
					continue
				}
				src, err := fs.ReadFile(sides[i], names[i])
				if err != nil {
					continue
				}
				at, number := 0, 1
				for at < len(src) && number < first+n {
					if number >= first {
						out[i][names[i]] = append(out[i][names[i]], at)
					}
					next := bytes.IndexByte(src[at:], '\n')
					if next < 0 {
						break
					}
					at, number = at+next+1, number+1
				}
			}
		}
	}
	return out
}

// equalChoice reports that git had an equal alignment to choose for the listed line at at, with every listed line
// then in a reported region. Either the block of added or removed lines that holds it could stand elsewhere with
// the same text, or a line of the same text that git left unlisted stands in a region, with only listed lines
// between the two.
func equalChoice(src []byte, listed []int, at int, covered func(int) bool) bool {
	var starts []int
	var texts []string
	off := 0
	for _, line := range bytes.SplitAfter(src, []byte("\n")) {
		starts, texts = append(starts, off), append(texts, string(line))
		off += len(line)
	}
	isListed := func(i int) bool { return slices.Contains(listed, starts[i]) }
	first := slices.Index(starts, at)
	end := first + 1
	for first > 0 && isListed(first-1) {
		first--
	}
	for end < len(starts) && isListed(end) {
		end++
	}
	all := func(from, to int) bool {
		for i := from; i < to; i++ {
			if !covered(starts[i]) {
				return false
			}
		}
		return true
	}
	at0 := slices.Index(starts, at)
	for _, twin := range []int{first - 1, end} {
		if twin >= 0 && twin < len(starts) && texts[twin] == texts[at0] && covered(starts[twin]) {
			return true
		}
	}
	for from, to := first, end; to < len(starts) && !isListed(to) && texts[from] == texts[to]; {
		from, to = from+1, to+1
		if all(from, to) {
			return true
		}
	}
	for from, to := first, end; from > 0 && !isListed(from-1) && texts[from-1] == texts[to-1]; {
		from, to = from-1, to-1
		if all(from, to) {
			return true
		}
	}
	return false
}

// gradeReceipt holds one commit of the repository to the row's bar. old and new are checkouts of its two sides.
func gradeReceipt(t *testing.T, reader *lang.Reader, language receiptLanguage, repo, from, to, old, new string) receiptCase {
	t.Helper()
	ctx := context.Background()
	out := receiptCase{Commit: to}
	fail := func(format string, args ...any) { out.Failures = append(out.Failures, fmt.Sprintf(format, args...)) }
	sides := [2]fs.FS{os.DirFS(old), os.DirFS(new)}
	var declared []string
	changedFiles := map[string]bool{} // files of the language changed on both sides, read natively
	native := map[string][]string{}
	status := strings.Split(strings.TrimSuffix(string(git(t, repo, "diff", "--no-renames", "--raw", "-z", from, to)), "\x00"), "\x00")
	for i := 0; i+1 < len(status); i += 2 {
		fields, path := strings.Fields(status[i]), status[i+1]
		address := strings.NewReplacer("%", "%25", "#", "%23").Replace(path)
		kind := fields[4]
		if kind == "A" || kind == "D" {
			out.AddedRemoved++
		}
		modeChanged := fields[0][1:] != fields[1]
		if kind != "M" || !language.reads(path) || modeChanged {
			declared = append(declared, address)
			continue
		}
		var src [2][]byte
		var err error
		for side := range src {
			if src[side], err = fs.ReadFile(sides[side], path); err != nil {
				t.Fatal(err)
			}
		}
		decls, gaps, err := language.changed(path, src[0], src[1], &out)
		if err != nil {
			declared = append(declared, address)
			continue
		}
		changedFiles[path] = true
		native[path] = decls
		out.Declarations += len(decls)
		out.Gaps += len(gaps)
		declared = append(append(declared, decls...), gaps...)
	}
	receipt := func(newFS fs.FS, list []string) change.Receipt {
		got, err := change.ReadReceipt(ctx, reader, sides[0], newFS, list, view.TreeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	full := receipt(sides[1], declared)
	out.Answer = full.Answer
	unread := map[string]bool{}
	for _, u := range full.Unknown {
		unread[u.Path] = true
		out.Unknown = append(out.Unknown, u.Reason)
	}
	slices.Sort(out.Unknown)
	out.Unknown = slices.Compact(out.Unknown)
	if full.Answer == change.ReceiptOutside {
		fail("full list reads outside")
	}
	reported := map[string]bool{}
	for _, r := range full.Regions {
		if !r.Declared {
			fail("undeclared %s %s", r.Kind, strings.Join(r.Addresses, " "))
		}
		if r.Kind != change.ReceiptSymbol || !changedFiles[r.Path] {
			continue
		}
		for _, a := range r.Addresses {
			bare, _, _ := strings.Cut(a, "~")
			reported[bare] = true
			if !slices.Contains(native[r.Path], bare) {
				fail("go/ast shows no change of %s", a)
			}
		}
	}
	for path, decls := range native {
		for _, d := range decls {
			if !unread[path] && !reported[d] {
				fail("missing %s", d)
			}
		}
	}
	lines := gitLines(git(t, repo, "diff", "--no-renames", "-U0", from, to), sides)
	regions := map[string][]change.ReceiptRegion{}
	for _, r := range slices.Concat(full.Regions, full.Moved) {
		regions[r.Path] = append(regions[r.Path], r)
	}
	for side, byPath := range lines {
		for path, offsets := range byPath {
			if unread[path] {
				continue
			}
			src, err := fs.ReadFile(sides[side], path)
			if err != nil {
				t.Fatal(err)
			}
			covered := func(at int) bool {
				return slices.ContainsFunc(regions[path], func(r change.ReceiptRegion) bool {
					spans := r.Old
					if side == 1 {
						spans = r.New
					}
					return r.Kind == change.ReceiptFile ||
						slices.ContainsFunc(spans, func(s change.ReceiptSpan) bool { return s.Start <= at && at < s.End })
				})
			}
			for _, at := range offsets {
				out.Lines++
				switch {
				case covered(at):
				case equalChoice(src, offsets, at, covered):
					out.EqualChoice++
				default:
					fail("side %d offset %d of %s is in no region", side, at, path)
				}
			}
		}
	}
	// Leave off one declaration, chosen by the commit. A file with no segment reader is not left off: undeclared,
	// it reads unknown and not outside.
	var readable []int
	for i, a := range declared {
		path, _, _ := strings.Cut(a, "#")
		if !language.eachNamed && !slices.Contains(native[path], a) {
			continue
		}
		if !unread[path] && slices.ContainsFunc(full.Regions, func(r change.ReceiptRegion) bool {
			return r.Path == path && (slices.Contains(r.Addresses, a) || path == a) &&
				(r.Kind != change.ReceiptFile || r.Change == change.ReceiptMode)
		}) {
			readable = append(readable, i)
		}
	}
	if len(readable) > 0 {
		out.LeftOff = true
		pick := readable[int(sha256.Sum256([]byte(to))[0])%len(readable)]
		gone := declared[pick]
		got := receipt(sides[1], slices.Delete(slices.Clone(declared), pick, pick+1))
		out.Without = got.Answer
		out.Named = slices.ContainsFunc(got.Regions, func(r change.ReceiptRegion) bool {
			return !r.Declared && (r.Path == gone || slices.ContainsFunc(r.Addresses, func(a string) bool {
				bare, _, _ := strings.Cut(a, "~")
				return bare == gone
			}))
		})
		if language.eachNamed && (got.Answer != change.ReceiptOutside || !out.Named) {
			fail("leaving off %s reads %s", gone, got.Answer)
		}
		if language.eachNamed {
			out.Without, out.Named = "", false
		}
	}
	// The patch form is graded for Go only.
	if !language.eachNamed {
		slices.Sort(out.Failures)
		return out
	}
	diff := git(t, repo, "diff", "-M", "--binary", "--full-index", from, to)
	switch patched, err := view.PatchTree(sides[0], diff); {
	case bytes.Contains(diff, []byte("\nGIT binary patch\n")):
		out.PatchForm = "binary"
	case err != nil:
		out.PatchForm = "differs"
		fail("patch: %v", err)
	default:
		out.PatchForm = "same"
		if !reflect.DeepEqual(receipt(patched, declared), full) {
			out.PatchForm = "differs"
			fail("the patch form differs")
		}
	}
	slices.Sort(out.Failures)
	return out
}

// recordReceipts grades the newest receiptPerSubject non-merge commits that change a .go file, from each pinned
// revision of the clones under dir. Each case is saved as it finishes, so a second start goes on.
func recordReceipts(t *testing.T, reader *lang.Reader, dir string, subjects []receiptSubject) {
	const receiptPerSubject = 80
	limit := receiptPerSubject
	if v, err := strconv.Atoi(os.Getenv("FATHOM_RECEIPT_LIMIT")); err == nil {
		limit = v
	}
	var cases []receiptCase
	if data, err := os.ReadFile(receiptOracle + "record.json"); err == nil {
		if err := json.Unmarshal(data, &cases); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range subjects {
		repo := filepath.Join(dir, s.Subject)
		var trees [2]string
		for i := range trees {
			trees[i] = filepath.Join(t.TempDir(), "tree")
			git(t, dir, "clone", "-q", "--shared", "--no-checkout", repo, trees[i])
		}
		commits := strings.Fields(string(git(t, repo, "log", "--no-merges", "--min-parents=1", "--format=%H", "-n", strconv.Itoa(limit), s.Revision, "--", "*.go")))
		for _, commit := range commits {
			if slices.ContainsFunc(cases, func(c receiptCase) bool { return c.Commit == commit }) {
				continue
			}
			from := strings.TrimSpace(string(git(t, repo, "rev-parse", commit+"^")))
			for i, sha := range []string{from, commit} {
				git(t, trees[i], "checkout", "-q", "-f", sha)
				git(t, trees[i], "clean", "-q", "-fdx")
			}
			c := gradeReceipt(t, reader, goReceipt, repo, from, commit, trees[0], trees[1])
			c.Subject = s.Subject
			cases = append(cases, c)
			data, err := json.MarshalIndent(cases, "", " ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(receiptOracle+"record.json", append(data, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestReceiptAgreesWithGitAndGoAst(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	var subjects []receiptSubject
	data, err := os.ReadFile(receiptOracle + "subjects.json")
	if err != nil || json.Unmarshal(data, &subjects) != nil {
		t.Fatalf("subjects.json: %v", err)
	}
	if dir := os.Getenv("FATHOM_RECEIPT_CLONES"); dir != "" {
		recordReceipts(t, reader, dir, subjects)
	}

	// equalChoice takes only an alignment with as many listed lines. The third line can stand for the first when
	// git left it unlisted. When git listed it too, standing for it would list one line less.
	for _, c := range []struct {
		listed []int
		want   bool
	}{{[]int{0}, true}, {[]int{0, 4}, false}} {
		if got := equalChoice([]byte("a\na\na\n"), c.listed, 0, func(at int) bool { return at == 4 }); got != c.want {
			t.Errorf("equalChoice with %v listed: %t", c.listed, got)
		}
	}

	// One authored commit, graded live.
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	write := func(files map[string]string) string {
		for name, src := range files {
			if src == "" {
				git(t, repo, "rm", "-q", name)
			} else if err := os.WriteFile(filepath.Join(repo, name), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git(t, repo, "add", "-A")
		git(t, repo, "commit", "-q", "-m", "c")
		return strings.TrimSpace(string(git(t, repo, "rev-parse", "HEAD")))
	}
	from := write(map[string]string{
		"a.go":    "package p\n\n// A is one.\nfunc A() {}\n\ntype T struct {\n\tF int\n}\n\nvar x, y = 1, 2\n\nfunc (t T) M() {}\n",
		"gone.go": "package p\n\nfunc G() {}\n",
	})
	to := write(map[string]string{
		"a.go":    "package p\n\n// A is one.\nfunc A() { _ = 1 }\n\nfunc B() {}\n\n// T is new text.\ntype T struct {\n\tF int\n\tH int\n}\n\nvar x, y = 1, 3\n\nfunc (t T) M() {}\n",
		"gone.go": "",
		"new.go":  "package p\n\nfunc N() {}\n",
	})
	var trees [2]string
	for i, sha := range []string{from, to} {
		trees[i] = filepath.Join(t.TempDir(), "tree")
		git(t, repo, "clone", "-q", repo, trees[i])
		git(t, trees[i], "checkout", "-q", sha)
	}
	live := gradeReceipt(t, reader, goReceipt, repo, from, to, trees[0], trees[1])
	if len(live.Failures) != 0 || live.Answer != change.ReceiptInside || !live.LeftOff || live.PatchForm != "same" || live.Declarations != 5 {
		t.Errorf("authored commit: %+v", live)
	}

	var cases []receiptCase
	data, err = os.ReadFile(receiptOracle + "record.json")
	if err != nil || json.Unmarshal(data, &cases) != nil {
		t.Fatalf("record.json: %v", err)
	}
	var total receiptCase
	inside := 0
	projects := map[string]bool{}
	for _, c := range cases {
		projects[c.Subject] = true
		total.Declarations += c.Declarations
		total.Gaps += c.Gaps
		total.AddedRemoved += c.AddedRemoved
		total.Lines += c.Lines
		total.EqualChoice += c.EqualChoice
		if c.Answer == change.ReceiptInside {
			inside++
		} else if c.Answer != change.ReceiptUnknown || len(c.Unknown) == 0 {
			t.Errorf("%s %s: answer %s with no reason", c.Subject, c.Commit, c.Answer)
		}
		if c.PatchForm == "differs" {
			t.Errorf("%s %s: the two input forms differ", c.Subject, c.Commit)
		}
		for _, f := range c.Failures {
			t.Errorf("%s %s: %s", c.Subject, c.Commit, f)
		}
	}
	if len(projects) < 3 || len(cases) < 150 || total.Declarations < 600 || total.Gaps < 100 || total.AddedRemoved < 50 {
		t.Errorf("short of the bar: %d projects, %d commits, %d declarations, %d gaps, %d added or removed", len(projects), len(cases), total.Declarations, total.Gaps, total.AddedRemoved)
	}
	if float64(inside) < 0.95*float64(len(cases)) {
		t.Errorf("%d of %d commits read inside", inside, len(cases))
	}
	t.Logf("%d commits, %d inside, %d declarations, %d gaps, %d added or removed", len(cases), inside, total.Declarations, total.Gaps, total.AddedRemoved)
	t.Logf("%d of %d listed lines are in a region only by another alignment of equal cost", total.EqualChoice, total.Lines)
}
