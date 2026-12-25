package claim_test

import (
	"encoding/json"
	"fmt"
	goscanner "go/scanner"
	"go/token"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/claim"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

type wordAt struct {
	Line int
	Word string
}

func (w *wordAt) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &[]any{&w.Line, &w.Word}) }

// nativeFile is what a native tokenizer lists of one file.
type nativeFile struct {
	Path     string   `json:"path"`
	Readable bool     `json:"readable"`
	Lines    int      `json:"lines"`
	Names    []wordAt `json:"names"`
	Other    []wordAt `json:"other"`
}

var (
	words      = regexp.MustCompile(`[\p{L}\p{N}_]+`)
	identifier = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_]*$`)
)

// goNative lists the Go files of a tree with go/scanner.
func goNative(t *testing.T, root string) []nativeFile {
	var out []nativeFile
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !strings.HasSuffix(file, ".go") {
			return err
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		row := nativeFile{Path: filepath.ToSlash(rel), Readable: true, Lines: strings.Count(strings.TrimSuffix(string(src), "\n"), "\n") + 1}
		f := token.NewFileSet().AddFile("", -1, len(src))
		var lex goscanner.Scanner
		lex.Init(f, src, func(token.Position, string) { row.Readable = false }, goscanner.ScanComments)
		for {
			pos, kind, text := lex.Scan()
			if kind == token.EOF {
				break
			}
			line := f.PositionFor(pos, false).Line
			switch kind {
			case token.IDENT:
				row.Names = append(row.Names, wordAt{line, text})
			case token.STRING, token.COMMENT:
				if value, err := strconv.Unquote(text); err == nil && text[0] == '"' {
					text = strings.ReplaceAll(value, "\n", " ")
				}
				for i, part := range strings.Split(text, "\n") {
					for _, word := range words.FindAllString(part, -1) {
						row.Other = append(row.Other, wordAt{line + i, word})
					}
				}
			}
		}
		out = append(out, row)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func pythonRows(t *testing.T, jsonl []byte) []nativeFile {
	var out []nativeFile
	for _, line := range strings.Split(strings.TrimSpace(string(jsonl)), "\n") {
		var row nativeFile
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(row.Path, ".py") || strings.HasSuffix(row.Path, ".pyi") {
			out = append(out, row)
		}
	}
	return out
}

type expected struct {
	path, name string
	line       int
	ground     claim.Ground
}

// The classes of a drawn claim and how many of each one project gives, by a fixed rule.
var quotas = map[string]int{"true": 250, "comment-or-string": 100, "one-line-off": 100, "other-false": 50}

// draw takes claims from the native lists only, by a fixed seed.
func draw(files []nativeFile) map[string][]expected {
	pools := map[string][]expected{}
	var every []string
	for _, f := range files {
		if !f.Readable {
			continue
		}
		names, other := map[wordAt]bool{}, map[wordAt]bool{}
		for _, w := range f.Names {
			names[w] = true
			every = append(every, w.Word)
		}
		for _, w := range f.Other {
			other[w] = true
		}
		truth := func(class string, line int, name string) {
			e := expected{path: f.Path, name: name, line: line, ground: claim.GroundNotWritten}
			switch at := (wordAt{line, name}); {
			case names[at]:
				e.ground = claim.GroundWritten
			case line > f.Lines:
				e.ground = claim.GroundNoLine
			case other[at]:
				e.ground = claim.GroundCommentOrString
			}
			if (class == "true") == (e.ground == claim.GroundWritten) {
				pools[class] = append(pools[class], e)
			}
		}
		for _, w := range f.Names {
			truth("true", w.Line, w.Word)
			for _, line := range []int{w.Line - 1, w.Line + 1} {
				if line >= 1 && line <= f.Lines {
					truth("one-line-off", line, w.Word)
				}
			}
			truth("other-false", f.Lines+1+w.Line%3, w.Word)
			pools["other-false"] = append(pools["other-false"], expected{"gone/" + f.Path, w.Word, w.Line, claim.GroundNoFile})
		}
		for _, w := range f.Other {
			if identifier.MatchString(w.Word) && !names[w] {
				truth("comment-or-string", w.Line, w.Word)
			}
		}
		if len(every) > 0 {
			for i := range min(f.Lines, 40) {
				truth("other-false", i+1, every[(i*31)%len(every)])
			}
		}
	}
	random := rand.New(rand.NewPCG(51, 1))
	for class, pool := range pools {
		slices.SortFunc(pool, func(a, b expected) int {
			return strings.Compare(fmt.Sprint(a.path, "\x00", a.line, a.name), fmt.Sprint(b.path, "\x00", b.line, b.name))
		})
		pools[class] = slices.Compact(pool)
	}
	for _, class := range []string{"true", "comment-or-string", "one-line-off", "other-false"} {
		pool := pools[class]
		random.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		pools[class] = pool[:min(len(pool), quotas[class])]
	}
	return pools
}

type tally struct {
	asked, unknown int
	right          map[string]int
}

// judge runs cite on the drawn claims. A definite answer that differs from the native list fails.
func judge(t *testing.T, binary, root string, pools map[string][]expected, total *tally) {
	for class, pool := range pools {
		for batch := range slices.Chunk(pool, 200) {
			args := []string{"cite", "-root", root}
			want := map[claim.Claim]claim.Ground{}
			for _, e := range batch {
				args = append(args, "-occurs", e.path+":"+strconv.Itoa(e.line)+"="+e.name)
				want[claim.Claim{Kind: claim.Occurs, Subject: e.path, Line: e.line, Name: e.name}] = e.ground
			}
			out, err := exec.Command(binary, args...).Output()
			if err != nil {
				t.Fatalf("cite: %v", err)
			}
			var report struct {
				Claims []claim.Cited `json:"claims"`
			}
			if err := json.Unmarshal(out, &report); err != nil {
				t.Fatal(err)
			}
			if len(report.Claims) != len(want) {
				t.Fatalf("%d answers for %d claims", len(report.Claims), len(want))
			}
			for _, got := range report.Claims {
				total.asked++
				truth := want[got.Claim]
				switch {
				case got.Answer == claim.Unknown:
					total.unknown++
				case got.Ground != truth || (got.Answer == claim.Yes) != (truth == claim.GroundWritten) ||
					(got.Answer == claim.Yes) != (len(got.Ranges) > 0):
					t.Errorf("%s:%d %s: %s %s, native %s", got.Subject, got.Line, class, got.Answer, got.Ground, truth)
				default:
					total.right[class]++
				}
			}
		}
	}
}

// The committed fixtures always run, with CPython 3.13.17 lists for Python. The pinned projects are folders named by
// FATHOM_LP251A_GO and FATHOM_LP251A_PY, separated as PATH is, and FATHOM_LP251A_PYTHON names that interpreter.
func TestCiteOccurrenceAgreesWithNativeTokens(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "fathom-lang")
	if out, err := exec.Command("go", "build", "-o", binary, "../../../cmd/fathom-lang").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	fixtures := filepath.Join("testdata", "occurs")
	recorded, err := os.ReadFile(filepath.Join(fixtures, "native.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for language, local := range map[string][]nativeFile{"GO": goNative(t, fixtures), "PY": pythonRows(t, recorded)} {
		total := tally{right: map[string]int{}}
		judge(t, binary, fixtures, draw(local), &total)
		if total.unknown != 0 || total.right["true"] < 10 || total.right["comment-or-string"] < 5 || total.right["one-line-off"] < 5 {
			t.Errorf("%s fixtures: %+v", language, total)
		}
		roots := filepath.SplitList(os.Getenv("FATHOM_LP251A_" + language))
		if len(roots) == 0 {
			continue
		}
		total = tally{right: map[string]int{}}
		for _, root := range roots {
			var files []nativeFile
			if language == "GO" {
				files = goNative(t, root)
			} else {
				rows, err := exec.Command(os.Getenv("FATHOM_LP251A_PYTHON"), "-I",
					"../../../calibration/oracles/lang-library/lp2-51a/native.py", root).Output()
				if err != nil {
					t.Fatalf("native.py: %v", err)
				}
				files = pythonRows(t, rows)
			}
			before := total.asked
			judge(t, binary, root, draw(files), &total)
			t.Logf("%s %s: %d files, %d claims", language, filepath.Base(root), len(files), total.asked-before)
		}
		t.Logf("%s: %+v", language, total)
		falses := total.right["comment-or-string"] + total.right["one-line-off"] + total.right["other-false"]
		if len(roots) < 3 || total.right["true"] < 500 || falses < 500 || total.right["comment-or-string"] < 100 ||
			total.right["one-line-off"] < 100 || total.unknown*20 > total.asked {
			t.Errorf("%s bar: %+v", language, total)
		}
	}
}

func TestCiteOccurrenceGrounds(t *testing.T) {
	read := &claim.Lexical{Dialect: "go", Lines: 3, Names: []claim.Written{{Name: "x", Ranges: []lang.SourceRange{{Line: 1}}, OtherLines: []int{2}}}}
	for _, c := range []struct {
		lex    *claim.Lexical
		line   int
		answer claim.Answer
		ground claim.Ground
	}{
		{read, 1, claim.Yes, claim.GroundWritten},
		{read, 2, claim.No, claim.GroundCommentOrString},
		{read, 3, claim.No, claim.GroundNotWritten},
		{read, 4, claim.No, claim.GroundNoLine},
		{&claim.Lexical{Dialect: "python", Missing: true}, 1, claim.No, claim.GroundNoFile},
		{&claim.Lexical{Dialect: "python", Skipped: coverage.CodeSyntaxError}, 1, claim.Unknown, claim.GroundUnreadFile},
		{&claim.Lexical{Missing: true}, 1, claim.Unknown, claim.GroundUnmeasured},
		{&claim.Lexical{Dialect: "java", Lines: 3}, 1, claim.Unknown, claim.GroundUnmeasured},
		{nil, 1, claim.Unknown, claim.GroundUnreadFile},
	} {
		got, err := claim.CiteClaims([]claim.Claim{{Kind: claim.Occurs, Subject: "a", Line: c.line, Name: "x"}}, []claim.File{{Path: "a", Lexical: c.lex}})
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Answer != c.answer || got[0].Ground != c.ground || c.answer == claim.No && got[0].Coverage.State != coverage.Vouched {
			t.Errorf("line %d %s: got %s %s %s", c.line, c.ground, got[0].Answer, got[0].Ground, got[0].Coverage.State)
		}
	}
	for _, c := range []claim.Claim{
		{Kind: claim.Occurs, Subject: "a", Line: 1}, {Kind: claim.Occurs, Subject: "a", Name: "x"},
		{Kind: claim.Occurs, Subject: "a", Line: 1, Name: "a b"}, {Kind: claim.Imports, Subject: "a", Target: "b", Name: "x"},
	} {
		if _, err := claim.CiteClaims([]claim.Claim{c}, nil); err == nil {
			t.Errorf("%+v: accepted", c)
		}
	}
}
