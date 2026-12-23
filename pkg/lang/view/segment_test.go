package view_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// checkPartition fails unless the regions are contiguous, non-empty, named and concatenate to src.
func checkPartition(t *testing.T, s view.Segmentation, src []byte) bool {
	t.Helper()
	var b []byte
	at := 0
	for _, r := range s.Regions {
		if r.Start != at || r.End <= r.Start || r.End > len(src) || r.Name == "" {
			t.Errorf("%s: bad region %+v after offset %d", s.Path, r, at)
			return false
		}
		at = r.End
		b = append(b, src[r.Start:r.End]...)
	}
	if string(b) != string(src) || s.Size != len(src) {
		t.Errorf("%s: regions do not concatenate to the input", s.Path)
		return false
	}
	return true
}

// The corpus is every .go and .md file of this repository, and the .py, .ts and .tsx files under testdata.
func TestSegmentRoundTripsCorpus(t *testing.T) {
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	root := filepath.Join("..", "..", "..")
	total, passed := map[string]int{}, map[string]int{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (strings.HasPrefix(name, ".") || name == "workspace" || name == "ref" || name == "tmp" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(name) {
		case ".go", ".md":
		case ".py", ".ts", ".tsx":
			if !strings.Contains(filepath.ToSlash(p), "/testdata/") {
				return nil
			}
		default:
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		res, err := rd.Extract(context.Background(), lang.File{Path: rel, Src: src})
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return nil
		}
		if !view.SegmentAdmits(res.Dialect) {
			t.Logf("not admitted: %s dialect=%q skipped=%q", rel, res.Dialect, res.Skipped)
			return nil
		}
		total[res.Dialect]++
		if checkPartition(t, view.SegmentFile(rel, src, res), src) {
			passed[res.Dialect]++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"go", "markdown", "python", "typescript"} {
		if total[d] == 0 || passed[d] != total[d] {
			t.Errorf("%s: %d of %d files round-trip", d, passed[d], total[d])
		}
		t.Logf("%s: %d of %d", d, passed[d], total[d])
	}
}

func regions(s view.Segmentation, src string) []string {
	var out []string
	for _, r := range s.Regions {
		out = append(out, r.Kind+" "+strings.Join(append([]string{r.Name}, r.Also...), ",")+" "+strings.ReplaceAll(src[r.Start:r.End], "\n", "|"))
	}
	return out
}

func TestSegmentRegions(t *testing.T) {
	src := "h\n\ndoc\nclass\na\nown\nb c\nend\n\ntail"
	sym := func(name string, line, end, doc int) lang.Symbol {
		return lang.Symbol{Key: name, Name: name, Kind: "K", Line: line, EndLine: end, DocLine: doc}
	}
	r := lang.Result{Dialect: "python", Symbols: []lang.Symbol{
		{Key: "<module>", Name: "<module>", Kind: "PythonModule", Line: 1, EndLine: 10},
		sym("C", 4, 8, 3), sym("C.a", 5, 5, 0), sym("C.b", 7, 7, 0), sym("C.c", 7, 7, 0),
	}}
	got := view.SegmentFile("x.py", []byte(src), r)
	want := []string{
		"header <file> h||", "gap C doc|class|", "symbol C.a a|", "gap C own|",
		"symbol C.b,C.c b c|", "gap C end|", "gap <file> |tail",
	}
	if g := regions(got, src); got.Status != view.SegmentComplete || !reflect.DeepEqual(g, want) {
		t.Errorf("status %s regions %q", got.Status, g)
	}
	checkPartition(t, got, []byte(src))
}

func TestSegmentPartial(t *testing.T) {
	src := "a\nb\nc\nd\n"
	known := lang.Symbol{Key: "k", Name: "k", Line: 4, EndLine: 4}
	for _, c := range []struct {
		name, reason string
		r            lang.Result
		want         []string
	}{
		{"unknown span", "span-unknown", lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "u", Name: "u", Line: 2}, known}},
			[]string{"header <file> a|", "gap u b|c|", "symbol k d|"}},
		{"past end", "span-unknown", lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "u", Name: "u", Line: 2, EndLine: 9}}},
			[]string{"header <file> a|", "gap u b|c|d|"}},
		{"inside a symbol", "span-unknown", lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "k", Name: "k", Line: 1, EndLine: 4}, {Key: "u", Name: "u", Line: 2}}},
			[]string{"symbol k a|", "gap u,k b|c|d|"}},
		{"same line", "span-unknown", lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "u1", Name: "u1", Line: 2}, {Key: "u2", Name: "u2", Line: 2}}},
			[]string{"header <file> a|", "gap u1,u2 b|c|d|"}},
		{"unplaced", "span-unknown span-unplaced:z span-unplaced:p", lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "z", Name: "z"}, {Key: "p", Name: "p", Line: 9, EndLine: 9}}},
			[]string{"gap <file> a|b|c|d|"}},
		{"incomplete", "incomplete", lang.Result{Dialect: "go", Incomplete: true}, []string{"gap <file> a|b|c|d|"}},
		{"skipped", "skipped", lang.Result{Dialect: "go", Skipped: "x", Symbols: []lang.Symbol{known}}, []string{"gap <file> a|b|c|d|"}},
		{"dialect", "unadmitted-dialect", lang.Result{Dialect: "rust", Symbols: []lang.Symbol{known}}, []string{"gap <file> a|b|c|d|"}},
	} {
		got := view.SegmentFile("x", []byte(src), c.r)
		if g := regions(got, src); got.Status != view.SegmentPartial || !reflect.DeepEqual(got.Reasons, strings.Fields(c.reason)) || !reflect.DeepEqual(g, c.want) {
			t.Errorf("%s: status %s reasons %v regions %q", c.name, got.Status, got.Reasons, g)
		}
	}
	if got := view.SegmentFile("e.go", nil, lang.Result{Dialect: "go"}); got.Status != view.SegmentComplete || got.Regions == nil || len(got.Regions) != 0 {
		t.Errorf("empty file: %+v", got)
	}
}
