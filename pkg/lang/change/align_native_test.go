package change_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

// alignCorpusDigest pins cases.json as record.py writes it from pins.json.
const alignCorpusDigest = "1674c2770aa173fd421ab2abee2f5ed433a63dee2aa5ca6dcaebc4b5161fd222"

// The bar of LP2-64a, per language.
const (
	alignProjects = 3
	alignFiles    = 100
	alignChanged  = 600
	alignTwice    = 40
	alignUnread   = 0.05
)

// alignAdded joined the corpus after the grouping rule changed. It is tallied
// on its own.
const alignAdded = "scrapy/scrapy"

const alignOracle = "../../../calibration/oracles/lang-library/lp2-64a/"

var alignSides = [3]string{"base", "ours", "theirs"}

type alignCase struct {
	Language string    `json:"language"`
	Project  string    `json:"project"`
	Merge    string    `json:"merge"`
	Path     string    `json:"path"`
	Blobs    [3]string `json:"blobs"`
	src      [3][]byte
}

// declarations is one side as its own parser reads it: a digest of each
// declaration's lines by key. It is nil when the parser refuses the side.
type declarations map[string]string

// goDeclarations reads the package level declarations with go/ast. A
// declaration is its whole lines from its doc comment.
func goDeclarations(src []byte) declarations {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(src), "\n")
	out := declarations{}
	add := func(key string, doc *ast.CommentGroup, from, to token.Pos) {
		if doc != nil {
			from = doc.Pos()
		}
		text := strings.Join(lines[fset.PositionFor(from, false).Line-1:fset.PositionFor(to, false).Line], "\n")
		sum := sha256.Sum256([]byte(text))
		out[key] += hex.EncodeToString(sum[:])
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			owner := file.Name.Name
			if d.Recv != nil {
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
					}
					break
				}
				recv := t.(*ast.Ident).Name
				owner = recv + "." + recv
			}
			add(owner+"."+d.Name.Name, d.Doc, d.Pos(), d.End())
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				var names []*ast.Ident
				var doc *ast.CommentGroup
				switch s := spec.(type) {
				case *ast.TypeSpec:
					names, doc = []*ast.Ident{s.Name}, s.Doc
				case *ast.ValueSpec:
					names, doc = s.Names, s.Doc
				}
				from, to := spec.Pos(), spec.End()
				if !d.Lparen.IsValid() {
					doc, from, to = d.Doc, d.Pos(), d.End()
				}
				for _, name := range names {
					// A blank var or const binds nothing: its lines are a gap.
					if name.Name != "_" {
						add(file.Name.Name+"."+name.Name, doc, from, to)
					}
				}
			}
		}
	}
	return out
}

// pythonDeclarations reads every side of every Python case with one run of
// oracle.py.
func pythonDeclarations(t *testing.T, cases []alignCase) map[[2]int]declarations {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	dir := t.TempDir()
	at := map[string][2]int{}
	args := []string{"-I", alignOracle + "oracle.py"}
	for i, c := range cases {
		for side, src := range c.src {
			if c.Language != "python" || src == nil {
				continue
			}
			name := filepath.Join(dir, strconv.Itoa(i), alignSides[side], path.Base(c.Path))
			if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, src, 0o600); err != nil {
				t.Fatal(err)
			}
			at[name] = [2]int{i, side}
			args = append(args, name)
		}
	}
	raw, err := exec.Command(python, args...).Output()
	if err != nil {
		t.Fatalf("oracle.py: %v", err)
	}
	var read map[string]declarations
	if err := json.Unmarshal(raw, &read); err != nil {
		t.Fatal(err)
	}
	out := map[[2]int]declarations{}
	for name, d := range read {
		out[at[name]] = d
	}
	return out
}

// nativeClass is what the two sides did to one declaration, "" for absent.
func nativeClass(base, ours, theirs string) string {
	switch {
	case ours == base && theirs == base:
		return change.AlignUnchanged
	case ours == theirs:
		return change.AlignSame
	case ours == base:
		return change.AlignTheirs
	case theirs == base:
		return change.AlignOurs
	case ours == "" || theirs == "":
		return change.AlignRemovedChanged
	}
	return change.AlignBoth
}

type alignTally struct {
	projects                        map[string]bool
	files, unread, changed, twice   int
	declarations, agreed, gaps, fmt int
	reasons                         map[string]int
}

// replayAlign compares AlignFile with the native parsers over cases.
func replayAlign(t *testing.T, cases []alignCase) map[string]*alignTally {
	t.Helper()
	python := pythonDeclarations(t, cases)
	tallies := map[string]*alignTally{}
	for i, c := range cases {
		group := c.Language
		if c.Project == alignAdded {
			group = alignAdded
		}
		tally := tallies[group]
		if tally == nil {
			tally = &alignTally{projects: map[string]bool{}, reasons: map[string]int{}}
			tallies[group] = tally
		}
		tally.files++
		tally.projects[c.Project] = true
		where := c.Project + " " + c.Merge + " " + c.Path

		var native [3]declarations
		refused := false
		keys := map[string]bool{}
		for side, src := range c.src {
			if src == nil {
				continue
			}
			if c.Language == "go" {
				native[side] = goDeclarations(src)
			} else {
				native[side] = python[[2]int{i, side}]
			}
			refused = refused || native[side] == nil
			for key := range native[side] {
				keys[key] = true
			}
		}
		want := map[string]string{}
		for key := range keys {
			class := nativeClass(native[0][key], native[1][key], native[2][key])
			want[key] = class
			if class != change.AlignUnchanged {
				tally.changed++
			}
			if class == change.AlignBoth || class == change.AlignRemovedChanged {
				tally.twice++
			}
		}

		got := align(t, c.Path, c.src[0], c.src[1], c.src[2])
		if got.Status != change.AlignComplete {
			tally.unread++
			for _, reason := range got.Reasons {
				_, reason, _ = strings.Cut(reason, ":")
				tally.reasons[reason]++
			}
			continue
		}
		if refused {
			t.Errorf("%s: read in whole, and the native parser refuses a side", where)
			continue
		}
		have := map[string]string{}
		for _, e := range got.Entries {
			if len(e.FormatOnly) != 0 {
				tally.fmt++
			}
			if e.Kind == change.AlignGap {
				tally.gaps++
				continue
			}
			_, key, _ := strings.Cut(e.Address, "#")
			have[key] = e.Class
		}
		for key, class := range want {
			tally.declarations++
			if have[key] == class {
				tally.agreed++
			} else {
				t.Errorf("%s: %s is %q, natively %q", where, key, have[key], class)
			}
		}
		for key := range have {
			if _, ok := want[key]; !ok {
				t.Errorf("%s: %s is no native declaration", where, key)
			}
		}
	}
	return tallies
}

// fixtureCases are the hand written triples.
func fixtureCases(t *testing.T) []alignCase {
	t.Helper()
	var out []alignCase
	for _, c := range []alignCase{{Language: "go", Path: "shop.go"}, {Language: "python", Path: "shop.py"}} {
		c.Project = "fixture"
		for side, name := range alignSides {
			src, err := os.ReadFile(filepath.Join("testdata", "align", c.Language, name+path.Ext(c.Path)))
			if err != nil {
				t.Fatal(err)
			}
			c.src[side] = src
		}
		out = append(out, c)
	}
	return out
}

// corpusCases reads what record.py wrote into dir.
func corpusCases(t *testing.T, dir string) []alignCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != alignCorpusDigest {
		t.Fatalf("cases.json is not the pinned corpus: %x", sum)
	}
	var cases []alignCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		for side, id := range c.Blobs {
			if id == "" {
				continue
			}
			src, err := os.ReadFile(filepath.Join(dir, "blobs", id))
			if err != nil {
				t.Fatal(err)
			}
			// An empty file is present: it is not a nil side.
			cases[i].src[side] = slices.Clip(append([]byte{}, src...))
		}
	}
	return cases
}

// The hand written triples always run. The pinned merges run when
// FATHOM_LP2_64A_ORACLE names the folder record.py filled.
func TestAlignAgreesWithNativeDeclarations(t *testing.T) {
	for language, tally := range replayAlign(t, fixtureCases(t)) {
		if tally.unread != 0 || tally.twice == 0 || tally.agreed != tally.declarations {
			t.Errorf("fixture %s: %+v", language, *tally)
		}
	}
	dir := os.Getenv("FATHOM_LP2_64A_ORACLE")
	if dir == "" {
		t.Log("set FATHOM_LP2_64A_ORACLE to the folder record.py writes to replay the pinned merges")
		return
	}
	tallies := replayAlign(t, corpusCases(t, dir))
	for _, language := range []string{"go", "python", alignAdded} {
		tally := tallies[language]
		if tally == nil {
			t.Fatalf("no %s case", language)
		}
		t.Logf("%s: %d projects, %d files, %d unread %v, %d changed, %d changed on both, %d of %d declarations agree, %d gaps, %d format only",
			language, len(tally.projects), tally.files, tally.unread, tally.reasons, tally.changed, tally.twice,
			tally.agreed, tally.declarations, tally.gaps, tally.fmt)
		if language != alignAdded && (len(tally.projects) < alignProjects || tally.files < alignFiles || tally.changed < alignChanged || tally.twice < alignTwice) {
			t.Errorf("%s: the corpus is under the bar", language)
		}
		if float64(tally.unread) > alignUnread*float64(tally.files) {
			t.Errorf("%s: %d of %d files read unknown", language, tally.unread, tally.files)
		}
	}
}
