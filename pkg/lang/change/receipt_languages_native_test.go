package change_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const languagesOracle = "../../../calibration/oracles/lang-library/lp2-53c/"

const receiptPerProject = 50

type languageDecl struct {
	Name        string
	First, Last int
	Flags       []string
}

type languageFile struct {
	Decls  []languageDecl
	Trivia []int
}

// listLanguage runs the native lister of the language over one side.
func listLanguage(t *testing.T, language, name string, src []byte) (languageFile, error) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "f"+path.Ext(name))
	if err := os.WriteFile(file, src, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", languagesOracle+"natives.cjs", file)
	if language == "python" {
		cmd = exec.Command("python3", "-I", languagesOracle+"natives.py", file)
	}
	var out languageFile
	data, err := cmd.Output()
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(data, &out)
}

// languageUnits reads one side natively. A comment or blank line outside a declaration is the declaration's when the
// segment view gives it to a region of that name. given holds those lines, left the comment lines it does not.
func languageUnits(t *testing.T, reader *lang.Reader, language, name string, src []byte) (units map[string][]string, flags map[string]map[string]bool, given, left []int, err error) {
	t.Helper()
	file, err := listLanguage(t, language, name, src)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	result, err := reader.Extract(context.Background(), lang.File{Path: name, Src: src})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var starts []int
	for at := 0; at < len(src); at = lineEnd(src, at) + 1 {
		starts = append(starts, at)
	}
	regions := view.SegmentFile(name, src, result).Regions
	names := func(line int) []string {
		for _, r := range regions {
			if line >= 1 && line <= len(starts) && r.Start <= starts[line-1] && starts[line-1] < r.End {
				return append([]string{r.Name}, r.Also...)
			}
		}
		return nil
	}
	inside := func(line int) bool {
		return slices.ContainsFunc(file.Decls, func(d languageDecl) bool { return d.First <= line && line <= d.Last })
	}
	free := map[int]bool{}
	for _, l := range file.Trivia {
		free[l] = l <= len(starts)
	}
	module := strings.TrimSuffix(path.Base(name), path.Ext(name))
	flags = map[string]map[string]bool{}
	var decls []nativeDecl
	taken := map[int]bool{}
	for _, d := range file.Decls {
		first, last := d.First, d.Last
		for free[first-1] && slices.Contains(names(first-1), d.Name) {
			first--
			if !inside(first) {
				taken[first] = true
			}
		}
		for free[last+1] && slices.Contains(names(last+1), d.Name) {
			last++
			if !inside(last) {
				taken[last] = true
			}
		}
		key := module + "." + d.Name
		decls = append(decls, nativeDecl{name: key, gap: d.Name, first: first, last: last})
		if flags[key] == nil {
			flags[key] = map[string]bool{}
		}
		for _, f := range d.Flags {
			flags[key][f] = true
		}
	}
	// A declaration that holds another one of a different span is its container.
	for i, d := range decls {
		best := -1
		for j, o := range decls {
			if o.first <= d.first && d.last <= o.last && (o.first != d.first || o.last != d.last) &&
				(best < 0 || o.last-o.first < decls[best].last-decls[best].first) {
				best = j
			}
		}
		if best >= 0 {
			decls[i].container = decls[best].name
		}
	}
	for l := range free {
		switch {
		case !free[l] || inside(l):
		case taken[l]:
			given = append(given, l)
		case len(strings.TrimSpace(string(src[starts[l-1]:lineEnd(src, starts[l-1])]))) > 0:
			left = append(left, l)
		}
	}
	return unitsOf(src, decls), flags, given, left, nil
}

func lineEnd(src []byte, from int) int {
	if i := strings.IndexByte(string(src[from:]), '\n'); i >= 0 {
		return from + i
	}
	return len(src)
}

// languageReceipt is the native reader of python or typescript. listed holds the lines git lists, by side and path,
// of the commit being graded.
func languageReceipt(t *testing.T, reader *lang.Reader, language string, listed *[2]map[string][]int) receiptLanguage {
	exts := []string{".py"}
	if language == "typescript" {
		exts = []string{".ts", ".tsx", ".mts", ".cts"}
	}
	return receiptLanguage{
		reads: func(name string) bool { return slices.Contains(exts, path.Ext(name)) },
		changed: func(name string, old, new []byte, count *receiptCase) (decls, gaps []string, err error) {
			var units [2]map[string][]string
			var flags [2]map[string]map[string]bool
			var given, left [2][]int
			for i, src := range [][]byte{old, new} {
				if units[i], flags[i], given[i], left[i], err = languageUnits(t, reader, language, name, src); err != nil {
					return nil, nil, err
				}
				for _, at := range listed[i][name] {
					line := 1 + strings.Count(string([][]byte{old, new}[i][:at]), "\n")
					if slices.Contains(given[i], line) {
						count.TriviaDecl++
					} else if slices.Contains(left[i], line) {
						count.TriviaGap++
					}
				}
			}
			for _, n := range changedUnits(units[0], units[1]) {
				if n[0] == '#' {
					esc := strings.NewReplacer("%", "%25", "#", "%23")
					gaps = append(gaps, esc.Replace(name)+"##"+esc.Replace(n[1:]))
					continue
				}
				decls = append(decls, lang.FormatSymbolAddress(name, n, ""))
				has := func(f string) int {
					if flags[0][n][f] || flags[1][n][f] {
						return 1
					}
					return 0
				}
				count.Nested += has("member")
				count.Decorated += has("decorator")
				count.Overloads += has("overload")
				count.Arrows += has("arrow")
			}
			return decls, gaps, nil
		},
	}
}

// failureKinds keeps what the proof reads of a case's failures: that there are some, and of which kinds. It drops
// the addresses, which would fill the record and may quote a test title.
func failureKinds(failures []string) (out []string) {
	for _, f := range failures {
		kind := f
		for start, name := range map[string]string{"side ": "listed line in no region", "undeclared ": "undeclared region",
			"go/ast shows no change": "reported and not changed natively", "missing ": "changed natively and not reported"} {
			if strings.HasPrefix(f, start) {
				kind = name
			}
		}
		out = append(out, kind)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// recordLanguage grades the newest receiptPerProject non-merge commits that change a file of the language, from each
// pinned revision of the clones under dir. Each case is saved as it finishes, so a second start goes on.
func recordLanguage(t *testing.T, reader *lang.Reader, dir, language string, subjects []receiptSubject) {
	limit := receiptPerProject
	if v, err := strconv.Atoi(os.Getenv("FATHOM_RECEIPT_LIMIT")); err == nil {
		limit = v
	}
	record := languagesOracle + "record-" + language + ".json"
	// A diagnosis keeps the addresses, in a folder of its own.
	keep := os.Getenv("FATHOM_RECEIPT_ADDRESSES")
	if keep != "" {
		record = filepath.Join(keep, "record-"+language+".json")
	}
	var cases []receiptCase
	if data, err := os.ReadFile(record); err == nil {
		if err := json.Unmarshal(data, &cases); err != nil {
			t.Fatal(err)
		}
	}
	patterns := []string{"*.py"}
	if language == "typescript" {
		patterns = []string{"*.ts", "*.tsx", "*.mts", "*.cts"}
	}
	for _, s := range subjects {
		repo := filepath.Join(dir, s.Subject)
		var trees [2]string
		for i := range trees {
			trees[i] = filepath.Join(t.TempDir(), "tree")
			git(t, dir, "clone", "-q", "--shared", "--no-checkout", repo, trees[i])
		}
		args := append([]string{"log", "--no-merges", "--min-parents=1", "--format=%H", "-n", strconv.Itoa(limit), s.Revision, "--"}, patterns...)
		for _, commit := range strings.Fields(string(git(t, repo, args...))) {
			if slices.ContainsFunc(cases, func(c receiptCase) bool { return c.Commit == commit }) {
				continue
			}
			from := strings.TrimSpace(string(git(t, repo, "rev-parse", commit+"^")))
			for i, sha := range []string{from, commit} {
				git(t, trees[i], "checkout", "-q", "-f", sha)
				git(t, trees[i], "clean", "-q", "-fdx")
			}
			listed := gitLines(git(t, repo, "diff", "--no-renames", "-U0", from, commit), [2]fs.FS{os.DirFS(trees[0]), os.DirFS(trees[1])})
			c := gradeReceipt(t, reader, languageReceipt(t, reader, language, &listed), repo, from, commit, trees[0], trees[1])
			c.Subject = s.Subject
			if keep == "" {
				c.Failures = failureKinds(c.Failures)
			}
			cases = append(cases, c)
			// One case is one line.
			lines := make([]string, len(cases))
			for i, c := range cases {
				data, err := json.Marshal(c)
				if err != nil {
					t.Fatal(err)
				}
				lines[i] = string(data)
			}
			if err := os.WriteFile(record, []byte("[\n"+strings.Join(lines, ",\n")+"\n]\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

type languageSubject struct {
	receiptSubject
	Language string `json:"language"`
}

// languageShort names what one language's record misses of the row's bar.
func languageShort(language string, cases []receiptCase) (short []string) {
	var total receiptCase
	inside, outside, leftOff, leftInside, named, failed := 0, 0, 0, 0, 0, 0
	projects := map[string]bool{}
	for _, c := range cases {
		projects[c.Subject] = true
		total.Declarations += c.Declarations
		total.Nested += c.Nested
		total.Gaps += c.Gaps
		total.Decorated += c.Decorated
		total.Overloads += c.Overloads
		total.Arrows += c.Arrows
		if len(c.Failures) > 0 {
			failed++
		}
		switch c.Answer {
		case change.ReceiptInside:
			inside++
		case change.ReceiptOutside:
			outside++
		}
		if c.LeftOff {
			leftOff++
			if c.Without == change.ReceiptInside {
				leftInside++
			}
			if c.Without == change.ReceiptOutside && c.Named {
				named++
			}
		}
	}
	need := func(what string, got, want int) {
		if got < want {
			short = append(short, fmt.Sprintf("%s %d of %d", what, got, want))
		}
	}
	need("projects", len(projects), 3)
	need("commits", len(cases), 100)
	need("declarations", total.Declarations, 400)
	need("nested", total.Nested, 50)
	need("gaps", total.Gaps, 60)
	need("decorated", total.Decorated, 15)
	need("overloads", total.Overloads, 15)
	// Python has no arrow function.
	if language == "typescript" {
		need("arrows", total.Arrows, 15)
	}
	need("inside", inside, (len(cases)*9+9)/10)
	need("outside and named", named, (leftOff*9+9)/10)
	for _, miss := range []struct {
		what string
		n    int
	}{{"full list outside", outside}, {"one left off inside", leftInside}, {"commits that disagree with git or the parser", failed}} {
		if miss.n > 0 {
			short = append(short, fmt.Sprintf("%s: %d", miss.what, miss.n))
		}
	}
	return short
}

// TestReceiptAgreesWithGitAndNativeLanguages holds the admission list of receipt to the recorded reading: a
// language answers only when its record meets the bar of LP2-53c.
func TestReceiptAgreesWithGitAndNativeLanguages(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	var subjects []languageSubject
	data, err := os.ReadFile(languagesOracle + "subjects.json")
	if err != nil || json.Unmarshal(data, &subjects) != nil {
		t.Fatalf("subjects.json: %v", err)
	}
	for language, file := range map[string]string{"python": "a.py", "typescript": "a.ts"} {
		// A recording reads one language, so two can run at once.
		if only := os.Getenv("FATHOM_RECEIPT_LANGUAGE"); only != "" && only != language {
			continue
		}
		if dir := os.Getenv("FATHOM_RECEIPT_CLONES"); dir != "" {
			var of []receiptSubject
			for _, s := range subjects {
				if s.Language == language {
					of = append(of, s.receiptSubject)
				}
			}
			restore := change.AdmitReceiptLanguage(language)
			recordLanguage(t, reader, dir, language, of)
			restore()
		}
		var cases []receiptCase
		data, err := os.ReadFile(languagesOracle + "record-" + language + ".json")
		if err != nil || json.Unmarshal(data, &cases) != nil {
			t.Fatalf("record-%s.json: %v", language, err)
		}
		short := languageShort(language, cases)
		t.Logf("%s: %d commits, short of the bar: %q", language, len(cases), short)
		src := map[string]string{"a.py": "x = 1\n", "a.ts": "const x = 1;\n"}[file]
		got, err := change.ReadReceipt(context.Background(), reader, files(file, src), files(file, strings.Replace(src, "1", "2", 1)), []string{file + "#a.x"}, view.TreeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if admitted := got.Answer == change.ReceiptInside; admitted != (len(short) == 0) {
			t.Errorf("%s answers %s, short of the bar: %q", language, got.Answer, short)
		}
	}
}
